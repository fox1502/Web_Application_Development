package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"media-pipeline/internal/mq"
	"media-pipeline/model"
)

func publish(ctx context.Context, ch *amqp.Channel, confirms <-chan amqp.Confirmation, msgID string, body []byte) error {
	err := ch.PublishWithContext(ctx, "", mq.QueueTasks, false, false, amqp.Publishing{
		ContentType:  "application/json",
		DeliveryMode: amqp.Persistent,
		MessageId:    msgID,
		Timestamp:    time.Now(),
		Body:         body,
	})
	if err != nil {
		return err
	}

	select {
	case c := <-confirms:
		if !c.Ack {
			return fmt.Errorf("broker nacked the message")
		}
	case <-ctx.Done():
		return ctx.Err()
	}
	return nil
}

func main() {
	filename := flag.String("file", "keynote.mp4", "ім'я вхідного файлу")
	res := flag.String("res", "1080p", "цільова роздільна здатність (360p, 480p, 720p, 1080p)")
	count := flag.Int("n", 1, "кількість завдань")
	bad := flag.Bool("bad", false, "надіслати пошкоджений JSON (піде в DLQ)")
	badRes := flag.Bool("bad-res", false, "надіслати завдання з непідтримуваною роздільною здатністю (піде в DLQ)")
	demo := flag.Bool("demo", false, "демо: 2 валідні + пошкоджений JSON + непідтримувана роздільна здатність")
	flag.Parse()

	log.Printf("[PRODUCER] Connecting to RabbitMQ at %s...", mq.URL())
	conn, err := mq.Dial(mq.URL(), 5)
	if err != nil {
		log.Fatalf("[PRODUCER] %v", err)
	}
	defer conn.Close()

	ch, err := conn.Channel()
	if err != nil {
		log.Fatalf("[PRODUCER] open channel: %v", err)
	}
	defer ch.Close()

	if err := mq.DeclareTopology(ch); err != nil {
		log.Fatalf("[PRODUCER] %v", err)
	}
	if err := ch.Confirm(false); err != nil {
		log.Fatalf("[PRODUCER] enable confirms: %v", err)
	}
	confirms := ch.NotifyPublish(make(chan amqp.Confirmation, 1))

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	sendTask := func(name, resolution string) {
		t := model.NewVideoTask(name, resolution)
		body, _ := json.Marshal(t)
		if err := publish(ctx, ch, confirms, t.ID, body); err != nil {
			log.Fatalf("[PRODUCER] publish failed: %v", err)
		}
		log.Printf("[PRODUCER] Published task ID=%s Filename=%q Res=%q", t.ID, t.Filename, t.Resolution)
	}
	sendBroken := func() {
		body := []byte(`{"id":"bad-task-payload","filename":"broken.mp4","resolu`)
		if err := publish(ctx, ch, confirms, "bad-task-payload", body); err != nil {
			log.Fatalf("[PRODUCER] publish failed: %v", err)
		}
		log.Printf("[PRODUCER] Published MALFORMED payload (ID=bad-task-payload)")
	}

	switch {
	case *demo:
		sendTask("keynote.mp4", "1080p")
		sendTask("intro.mov", "720p")
		sendBroken()
		sendTask("legacy.avi", "8k")
	case *bad:
		sendBroken()
	case *badRes:
		sendTask(*filename, "8k")
	default:
		for i := 0; i < *count; i++ {
			sendTask(*filename, *res)
		}
	}
}
