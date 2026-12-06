package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	pb "media-service/proto"
)

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func fmtTime(unix int64) string {
	return time.Unix(unix, 0).Format("2006-01-02 15:04:05")
}

func main() {
	addr := getenv("MEDIA_ADDR", "localhost:50051")
	apiKey := getenv("MEDIA_API_KEY", "secret-media-token")

	fmt.Println("=== Media Processing Service CLI Client ===")
	fmt.Println()

	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatalf("failed to create client: %v", err)
	}
	defer conn.Close()
	client := pb.NewMediaServiceClient(conn)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	req := &pb.ProcessMediaRequest{
		ClientId:     "client-service-01",
		Filename:     "input_video.mov",
		TargetFormat: pb.MediaFormat_MEDIA_FORMAT_MP4,
		QualityLevel: 80,
	}

	fmt.Println("[Step 1] Attempting RPC call WITHOUT authentication metadata...")
	if _, err := client.SubmitJob(ctx, req); err != nil {
		if st, ok := status.FromError(err); ok && st.Code() == codes.Unauthenticated {
			fmt.Printf("[ERROR] Server responded with gRPC error: %v\n", err)
			fmt.Println("[INFO] Authentication enforcement verified successfully.")
		} else {
			log.Fatalf("unexpected error: %v", err)
		}
	} else {
		log.Fatal("expected Unauthenticated error, but call succeeded")
	}
	fmt.Println()

	badCtx := metadata.NewOutgoingContext(ctx, metadata.Pairs("x-api-key", "wrong-key"))
	if _, err := client.SubmitJob(badCtx, req); status.Code(err) == codes.Unauthenticated {
		fmt.Println("[INFO] Call with an INCORRECT key was rejected as well (Unauthenticated).")
	} else {
		log.Fatalf("expected Unauthenticated for wrong key, got: %v", err)
	}
	fmt.Println()

	authCtx := metadata.NewOutgoingContext(ctx, metadata.Pairs("x-api-key", apiKey))

	fmt.Printf("[Step 2] Sending SubmitJob request with valid metadata (x-api-key: %s)...\n", apiKey)
	job, err := client.SubmitJob(authCtx, req)
	if err != nil {
		log.Fatalf("SubmitJob failed: %v", err)
	}
	fmt.Println("[SUCCESS] Job created successfully:")
	fmt.Printf("  - Job ID:       %s\n", job.GetJobId())
	fmt.Printf("  - Initial State: %s\n", job.GetStatus())
	fmt.Printf("  - Submitted At:  %s\n", fmtTime(job.GetCreatedAt()))
	fmt.Println()

	fmt.Println("[Step 3] Subscribing to Server Streaming: TrackProgress...")
	stream, err := client.TrackProgress(authCtx, &pb.GetJobStatusRequest{JobId: job.GetJobId()})
	if err != nil {
		log.Fatalf("TrackProgress failed: %v", err)
	}
	for {
		upd, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			log.Fatalf("stream error: %v", err)
		}
		suffix := "..."
		if upd.GetIsCompleted() {
			suffix = "!"
		}
		fmt.Printf("  [%d%%] %s%s\n", upd.GetProgressPercent(), upd.GetCurrentStage(), suffix)
	}
	fmt.Println()

	fmt.Println("[Step 4] Checking final job status via GetJobStatus RPC...")
	final, err := client.GetJobStatus(authCtx, &pb.GetJobStatusRequest{JobId: job.GetJobId()})
	if err != nil {
		log.Fatalf("GetJobStatus failed: %v", err)
	}
	fmt.Printf("  - Current Status: %s\n", final.GetStatus())
	fmt.Printf("  - Progress:       %d%%\n", final.GetProgressPercent())
	fmt.Printf("  - Completed At:   %s\n", fmtTime(final.GetCompletedAt()))
	fmt.Println()

	if _, err := client.GetJobStatus(authCtx, &pb.GetJobStatusRequest{JobId: "no-such-id"}); status.Code(err) == codes.NotFound {
		fmt.Println("[INFO] Unknown job_id correctly returns codes.NotFound.")
		fmt.Println()
	}

	fmt.Println("=== Processing pipeline finished successfully ===")
}
