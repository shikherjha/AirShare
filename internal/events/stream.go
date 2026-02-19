// Package events provides Redis Streams-based event publishing and consuming
// for the ride lifecycle. This implements the event-driven architecture pattern.
//
// In production, Redis Streams can be swapped with Apache Kafka for:
//   - Higher throughput (100k+ msg/s)
//   - Multi-consumer-group replay
//   - Cross-datacenter replication
//
// Redis Streams is used here because:
//   - Already in infrastructure (no extra Docker service)
//   - Same semantics: ordered, persistent, consumer groups
//   - Good enough for 10k concurrent users
//
// Event Types:
//   - ride.requested  → New ride request received
//   - ride.matched    → Passenger matched to existing ride
//   - ride.created    → New ride created (no match found)
//   - ride.cancelled  → Passenger cancelled from ride
//   - ride.completed  → Ride completed
package events

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	// StreamName is the Redis Stream key for ride events.
	StreamName = "airshare:events"

	// ConsumerGroup is the default consumer group.
	ConsumerGroup = "airshare-workers"

	// Event types
	EventRideRequested = "ride.requested"
	EventRideMatched   = "ride.matched"
	EventRideCreated   = "ride.created"
	EventRideCancelled = "ride.cancelled"
	EventRideCompleted = "ride.completed"
)

// Event represents a ride lifecycle event.
type Event struct {
	Type        string                 `json:"type"`
	Timestamp   time.Time              `json:"timestamp"`
	RideID      string                 `json:"ride_id,omitempty"`
	PassengerID string                 `json:"passenger_id,omitempty"`
	Data        map[string]interface{} `json:"data,omitempty"`
}

// Stream wraps Redis Streams operations.
type Stream struct {
	rdb *redis.Client
}

// NewStream creates a new event stream.
func NewStream(rdb *redis.Client) *Stream {
	return &Stream{rdb: rdb}
}

// Init creates the consumer group if it doesn't exist.
func (s *Stream) Init(ctx context.Context) error {
	// Create consumer group. MKSTREAM creates the stream if it doesn't exist.
	err := s.rdb.XGroupCreateMkStream(ctx, StreamName, ConsumerGroup, "0").Err()
	if err != nil {
		// "BUSYGROUP" means group already exists — that's fine.
		if err.Error() != "BUSYGROUP Consumer Group name already exists" {
			return fmt.Errorf("create consumer group: %w", err)
		}
	}
	log.Printf("[Events] Stream '%s' initialized with consumer group '%s'", StreamName, ConsumerGroup)
	return nil
}

// Publish sends an event to the stream.
// Uses XADD with auto-generated ID and MAXLEN ~ 10000 for bounded memory.
//
// Complexity: O(1) amortized (Redis XADD with capped length).
func (s *Stream) Publish(ctx context.Context, event Event) error {
	event.Timestamp = time.Now().UTC()

	dataJSON, err := json.Marshal(event.Data)
	if err != nil {
		dataJSON = []byte("{}")
	}

	return s.rdb.XAdd(ctx, &redis.XAddArgs{
		Stream: StreamName,
		MaxLen: 10000, // cap at 10k events to bound memory
		Approx: true,  // ~ for performance
		Values: map[string]interface{}{
			"type":         event.Type,
			"timestamp":    event.Timestamp.Format(time.RFC3339Nano),
			"ride_id":      event.RideID,
			"passenger_id": event.PassengerID,
			"data":         string(dataJSON),
		},
	}).Err()
}

// Consume reads events from the stream using the consumer group.
// This is a blocking read with the given timeout.
// Returns events and their stream IDs for acknowledgment.
func (s *Stream) Consume(ctx context.Context, consumerName string, count int64, blockMs int64) ([]redis.XMessage, error) {
	results, err := s.rdb.XReadGroup(ctx, &redis.XReadGroupArgs{
		Group:    ConsumerGroup,
		Consumer: consumerName,
		Streams:  []string{StreamName, ">"},
		Count:    count,
		Block:    time.Duration(blockMs) * time.Millisecond,
	}).Result()
	if err != nil {
		if err == redis.Nil {
			return nil, nil // no new messages
		}
		return nil, err
	}

	if len(results) == 0 {
		return nil, nil
	}
	return results[0].Messages, nil
}

// Ack acknowledges processed events.
func (s *Stream) Ack(ctx context.Context, ids ...string) error {
	return s.rdb.XAck(ctx, StreamName, ConsumerGroup, ids...).Err()
}

// GetStreamInfo returns stream metadata (length, groups, etc.).
func (s *Stream) GetStreamInfo(ctx context.Context) (*redis.XInfoStream, error) {
	return s.rdb.XInfoStream(ctx, StreamName).Result()
}

// GetRecentEvents returns the last N events from the stream.
func (s *Stream) GetRecentEvents(ctx context.Context, count int64) ([]Event, error) {
	messages, err := s.rdb.XRevRangeN(ctx, StreamName, "+", "-", count).Result()
	if err != nil {
		return nil, err
	}

	events := make([]Event, 0, len(messages))
	for _, msg := range messages {
		evt := Event{
			Type:        msg.Values["type"].(string),
			RideID:      msg.Values["ride_id"].(string),
			PassengerID: msg.Values["passenger_id"].(string),
		}
		if ts, ok := msg.Values["timestamp"].(string); ok {
			evt.Timestamp, _ = time.Parse(time.RFC3339Nano, ts)
		}
		if dataStr, ok := msg.Values["data"].(string); ok {
			json.Unmarshal([]byte(dataStr), &evt.Data)
		}
		events = append(events, evt)
	}
	return events, nil
}

// StartWorker launches a background goroutine that consumes and logs events.
// In production, this would trigger side effects (notifications, analytics, etc.).
func (s *Stream) StartWorker(ctx context.Context, consumerName string) {
	go func() {
		log.Printf("[Events] Worker '%s' started", consumerName)
		for {
			select {
			case <-ctx.Done():
				log.Printf("[Events] Worker '%s' stopped", consumerName)
				return
			default:
				messages, err := s.Consume(ctx, consumerName, 10, 1000)
				if err != nil {
					log.Printf("[Events] Worker consume error: %v", err)
					time.Sleep(time.Second)
					continue
				}

				for _, msg := range messages {
					eventType := msg.Values["type"]
					rideID := msg.Values["ride_id"]
					passengerID := msg.Values["passenger_id"]

					log.Printf("[Events] Processed: type=%s ride=%s passenger=%s",
						eventType, rideID, passengerID)

					// Acknowledge the message.
					if err := s.Ack(ctx, msg.ID); err != nil {
						log.Printf("[Events] Ack error: %v", err)
					}
				}
			}
		}
	}()
}
