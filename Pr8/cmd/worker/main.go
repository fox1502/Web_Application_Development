package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"media-pipeline/internal/mq"
	"media-pipeline/model"
)

const consumerTag = "video-worker"

const processTime = 1 * time.Second

func worker(id int, msgs <-chan amqp.Delivery, wg *sync.WaitGroup) {
	defer wg.Done()
	name := fmt.Sprintf("WORKER-%d", id)

	for msg := range msgs {
		task, err := model.Decode(msg.Body)
		if err != nil {
			log.Printf("[%s] Received task ID=%s (invalid payload)", name, msg.MessageId)
			log.Printf("[%s] [ERROR] %v -> Sending NACK (requeue=false) to DLX", name, err)
			if nerr := msg.Nack(false, false); nerr != nil {
				log.Printf("[%s] nack failed: %v", name, nerr)
			}
			continue
		}

		log.Printf("[%s] Received task ID=%s Filename=%q Res=%q", name, task.ID, task.Filename, task.Resolution)
		time.Sleep(processTime)
		if err := msg.Ack(false); err != nil {
			log.Printf("[%s] ack failed: %v", name, err)
			continue
		}
		log.Printf("[%s] [DONE] Task ID=%s processed successfully -> Sending ACK", name, task.ID)
	}
	log.Printf("[%s] Stopped", name)
}

func main() {
	workers := flag.Int("workers", 3, "кількість горутин-воркерів")
	prefetch := flag.Int("prefetch", 3, "QoS prefetch count")
	flag.Parse()

	log.Printf("[WORKER] Connecting to RabbitMQ at %s...", mq.URL())
	conn, err := mq.Dial(mq.URL(), 5)
	if err != nil {
		log.Fatalf("[WORKER] %v", err)
	}
	defer conn.Close()

	ch, err := conn.Channel()
	if err != nil {
		log.Fatalf("[WORKER] open channel: %v", err)
	}
	defer ch.Close()

	log.Println("[WORKER] Successfully connected. Declaring queues and DLX binding...")
	if err := mq.DeclareTopology(ch); err != nil {
		log.Fatalf("[WORKER] %v", err)
	}

	if err := ch.Qos(*prefetch, 0, false); err != nil {
		log.Fatalf("[WORKER] set QoS: %v", err)
	}

	msgs, err := ch.Consume(mq.QueueTasks, consumerTag, false, false, false, false, nil)
	if err != nil {
		log.Fatalf("[WORKER] consume: %v", err)
	}

	log.Printf("[WORKER] Starting Worker Pool with %d concurrent goroutines (QoS Prefetch=%d)...", *workers, *prefetch)
	var wg sync.WaitGroup
	for i := 1; i <= *workers; i++ {
		wg.Add(1)
		go worker(i, msgs, &wg)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	connClosed := conn.NotifyClose(make(chan *amqp.Error, 1))
	select {
	case <-ctx.Done():
		log.Println("[WORKER] Shutdown signal received: stop consuming, waiting for active tasks...")
		if err := ch.Cancel(consumerTag, false); err != nil {
			log.Printf("[WORKER] cancel consumer: %v", err)
		}
	case e := <-connClosed:
		log.Printf("[WORKER] Connection lost: %v", e)
	}

	wg.Wait()
	log.Println("[WORKER] All workers finished. Bye!")
}
