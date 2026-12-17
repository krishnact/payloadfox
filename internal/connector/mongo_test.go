package connector

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func TestMongoValidation(t *testing.T) {
	s := mongoSender{}
	cfg := Config{Target: map[string]any{}}
	if res := s.Send(context.Background(), cfg, []byte(`{}`)); res.OK || res.Retry {
		t.Errorf("missing uri must fail permanently: %+v", res)
	}
	cfg.Target["uri"] = "mongodb://127.0.0.1:1/"
	if res := s.Send(context.Background(), cfg, []byte(`{}`)); res.OK || res.Retry {
		t.Errorf("missing db must fail permanently: %+v", res)
	}
}

func TestPermanentMongo(t *testing.T) {
	if permanentMongo(nil) {
		t.Error("nil must not be permanent")
	}
	if permanentMongo(errors.New("connection refused")) {
		t.Error("connection errors must retry")
	}
}

// TestMongoLive round-trips a document through a real MongoDB. Runs only
// when MONGO_TEST_URI is set (local broker or CI service).
func TestMongoLive(t *testing.T) {
	uri := os.Getenv("MONGO_TEST_URI")
	if uri == "" {
		t.Skip("MONGO_TEST_URI not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	var cl *mongo.Client
	var err error
	for i := 0; i < 30; i++ {
		cl, err = mongo.Connect(ctx, options.Client().ApplyURI(uri))
		if err == nil {
			if perr := cl.Ping(ctx, nil); perr == nil {
				break
			} else {
				err = perr
			}
		}
		time.Sleep(2 * time.Second)
	}
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer cl.Disconnect(ctx)
	// Optional pipeline proof first: verify a document written by a real
	// delivery before this test resets the collection.
	if eid := os.Getenv("MONGO_VERIFY_EVENT_ID"); eid != "" {
		var pdoc bson.M
		if err := cl.Database("payloadfox_e2e").Collection("events").FindOne(ctx, bson.M{"_id": eid}).Decode(&pdoc); err != nil {
			t.Fatalf("pipeline doc %s: %v", eid, err)
		}
		if typ, _ := pdoc["event_type"].(string); typ != "order.created" {
			t.Errorf("pipeline doc type: %v", pdoc)
		} else {
			t.Logf("pipeline doc: %v", pdoc)
		}
	}
	coll := cl.Database("payloadfox_e2e").Collection("events")
	_ = coll.Drop(ctx)
	defer coll.Drop(ctx)
	res := mongoSender{}.Send(ctx, Config{
		Target: map[string]any{
			"uri": uri, "db": "payloadfox_e2e", "collection": "events",
		},
		Timeout:    10 * time.Second,
		EventID:    "evt_live",
		EventType:  "order.created",
		DeliveryID: "del_live",
	}, []byte(`{"order_id":"LIVE-1"}`))
	if !res.OK {
		t.Fatalf("send: %+v", res)
	}
	var got struct {
		ID      string `bson:"_id"`
		Type    string `bson:"event_type"`
		Payload bson.M `bson:"payload"`
	}
	if err := coll.FindOne(ctx, bson.M{"_id": "evt_live"}).Decode(&got); err != nil {
		t.Fatalf("read back: %v", err)
	}
	if got.Type != "order.created" || got.Payload["order_id"] != "LIVE-1" {
		t.Errorf("doc: %+v", got)
	}
	// Idempotent redelivery overwrites instead of duplicating.
	res = mongoSender{}.Send(ctx, Config{
		Target:    map[string]any{"uri": uri, "db": "payloadfox_e2e", "collection": "events"},
		EventID:   "evt_live",
		EventType: "order.created",
	}, []byte(`{"order_id":"LIVE-1"}`))
	if !res.OK {
		t.Fatalf("redelivery: %+v", res)
	}
	n, err := coll.CountDocuments(ctx, bson.M{})
	if err != nil || n != 1 {
		t.Errorf("duplicate docs: n=%d err=%v", n, err)
	}
}
