package main

import (
	"context"
	"crypto/subtle"
	"log"
	"net"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"

	pb "media-service/proto"
)

const (
	listenAddr      = ":50051"
	defaultAPIKey   = "secret-media-token"
	stageStepPeriod = 700 * time.Millisecond
)

var apiKey = getenv("MEDIA_API_KEY", defaultAPIKey)

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

type job struct {
	ID          string
	Filename    string
	Format      pb.MediaFormat
	Quality     int32
	Status      string
	Progress    int32
	CreatedAt   int64
	CompletedAt int64
}

type server struct {
	pb.UnimplementedMediaServiceServer

	mu   sync.RWMutex
	jobs map[string]*job
}

func newServer() *server {
	return &server{jobs: make(map[string]*job)}
}

func (s *server) SubmitJob(_ context.Context, req *pb.ProcessMediaRequest) (*pb.JobResponse, error) {
	if req.GetFilename() == "" {
		return nil, status.Error(codes.InvalidArgument, "filename is required")
	}
	if req.GetTargetFormat() == pb.MediaFormat_MEDIA_FORMAT_UNSPECIFIED {
		return nil, status.Error(codes.InvalidArgument, "target_format must be specified")
	}
	if q := req.GetQualityLevel(); q < 1 || q > 100 {
		return nil, status.Errorf(codes.InvalidArgument, "quality_level must be in range 1..100, got %d", q)
	}

	j := &job{
		ID:        uuid.NewString(),
		Filename:  req.GetFilename(),
		Format:    req.GetTargetFormat(),
		Quality:   req.GetQualityLevel(),
		Status:    "QUEUED",
		CreatedAt: time.Now().Unix(),
	}

	s.mu.Lock()
	s.jobs[j.ID] = j
	s.mu.Unlock()

	log.Printf("[STORAGE] Job registered: ID=%s Filename=%s TargetFormat=%s Status=%s",
		j.ID, j.Filename, j.Format, j.Status)

	return &pb.JobResponse{JobId: j.ID, Status: j.Status, CreatedAt: j.CreatedAt}, nil
}

func (s *server) GetJobStatus(_ context.Context, req *pb.GetJobStatusRequest) (*pb.JobStatusResponse, error) {
	j, ok := s.snapshot(req.GetJobId())
	if !ok {
		return nil, status.Errorf(codes.NotFound, "job %q not found", req.GetJobId())
	}
	return &pb.JobStatusResponse{
		JobId:           j.ID,
		Status:          j.Status,
		ProgressPercent: j.Progress,
		CompletedAt:     j.CompletedAt,
	}, nil
}

func (s *server) snapshot(id string) (job, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	j, ok := s.jobs[id]
	if !ok {
		return job{}, false
	}
	return *j, true
}

func (s *server) update(id string, fn func(*job)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j, ok := s.jobs[id]; ok {
		fn(j)
	}
}

var stages = []struct {
	percent int32
	name    string
}{
	{25, "Demuxing input stream"},
	{50, "Encoding video frames"},
	{75, "Remuxing audio and headers"},
	{100, "Process completed successfully"},
}

func (s *server) TrackProgress(req *pb.GetJobStatusRequest, stream pb.MediaService_TrackProgressServer) error {
	id := req.GetJobId()
	cur, ok := s.snapshot(id)
	if !ok {
		return status.Errorf(codes.NotFound, "job %q not found", id)
	}

	log.Printf("[STREAM] Client connected to track progress for JobID=%s", id)

	if cur.Status == "COMPLETED" {
		return stream.Send(&pb.ProgressUpdate{
			JobId:           id,
			CurrentStage:    "Process completed successfully",
			ProgressPercent: 100,
			IsCompleted:     true,
		})
	}

	s.update(id, func(j *job) { j.Status = "PROCESSING" })

	ticker := time.NewTicker(stageStepPeriod)
	defer ticker.Stop()

	for _, st := range stages {
		select {
		case <-stream.Context().Done():

			log.Printf("[STREAM] JobID=%s cancelled by client: %v", id, stream.Context().Err())
			s.update(id, func(j *job) {
				if j.Status != "COMPLETED" {
					j.Status = "QUEUED"
				}
			})
			return status.Error(codes.Canceled, "Client canceled tracking")
		case <-ticker.C:
		}

		done := st.percent == 100
		s.update(id, func(j *job) {
			j.Progress = st.percent
			if done {
				j.Status = "COMPLETED"
				j.CompletedAt = time.Now().Unix()
			}
		})

		if err := stream.Send(&pb.ProgressUpdate{
			JobId:           id,
			CurrentStage:    st.name,
			ProgressPercent: st.percent,
			IsCompleted:     done,
		}); err != nil {
			return err
		}
		log.Printf("[STREAM] JobID=%s -> Sent stage %q (%d%%)", id, st.name, st.percent)
	}

	log.Printf("[STREAM] Progress tracking finished for JobID=%s", id)
	return nil
}

func authorize(ctx context.Context) error {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return status.Error(codes.Unauthenticated, "Invalid or missing API key")
	}
	keys := md.Get("x-api-key")
	if len(keys) == 0 || subtle.ConstantTimeCompare([]byte(keys[0]), []byte(apiKey)) != 1 {
		return status.Error(codes.Unauthenticated, "Invalid or missing API key")
	}
	return nil
}

func clientAddr(ctx context.Context) string {
	if p, ok := peer.FromContext(ctx); ok && p.Addr != nil {
		return p.Addr.String()
	}
	return "unknown"
}

func authLabel(err error) string {
	if status.Code(err) == codes.Unauthenticated {
		return "REJECTED"
	}
	return "SUCCESS"
}

func serverInterceptor(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	start := time.Now()
	client := clientAddr(ctx)

	var (
		resp any
		err  error
	)
	if err = authorize(ctx); err == nil {
		resp, err = handler(ctx, req)
	}

	log.Printf("[INTERCEPTOR] Unary call Method=%s Client=%s Auth=%s Status=%s Duration=%s",
		info.FullMethod, client, authLabel(err), status.Code(err), time.Since(start))
	return resp, err
}

func streamInterceptor(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
	start := time.Now()
	client := clientAddr(ss.Context())

	err := authorize(ss.Context())
	if err == nil {
		err = handler(srv, ss)
	}

	log.Printf("[INTERCEPTOR] Stream call Method=%s Client=%s Auth=%s Status=%s Duration=%s",
		info.FullMethod, client, authLabel(err), status.Code(err), time.Since(start))
	return err
}

func main() {
	lis, err := net.Listen("tcp", listenAddr)
	if err != nil {
		log.Fatalf("failed to listen on %s: %v", listenAddr, err)
	}

	grpcServer := grpc.NewServer(
		grpc.UnaryInterceptor(serverInterceptor),
		grpc.StreamInterceptor(streamInterceptor),
	)
	pb.RegisterMediaServiceServer(grpcServer, newServer())

	go func() {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
		<-sig
		log.Println("[SERVER] Shutting down gracefully...")
		grpcServer.GracefulStop()
	}()

	log.Printf("[SERVER] Starting Media Processing gRPC service on %s...", listenAddr)
	if err := grpcServer.Serve(lis); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
