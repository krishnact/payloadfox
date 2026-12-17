package connector

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// MongoSender upserts event documents into a MongoDB collection (PRD §5.14).
// target_config: {"uri":"mongodb://127.0.0.1:27017","db":"payloadfox",
// "collection":"events"}. One document per event keyed by _id == event_id, so
// redeliveries overwrite instead of duplicating.
type mongoSender struct{}

func init() { Register("mongo", mongoSender{}) }

var mongoClients sync.Map // uri -> *mongo.Client

func mongoClient(uri string) (*mongo.Client, error) {
	if uri == "" {
		return nil, fmt.Errorf("mongo destination needs uri")
	}
	if c, ok := mongoClients.Load(uri); ok {
		return c.(*mongo.Client), nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	c, err := mongo.Connect(ctx, options.Client().ApplyURI(uri))
	if err != nil {
		return nil, err
	}
	if err := c.Ping(ctx, nil); err != nil {
		_ = c.Disconnect(ctx)
		return nil, err
	}
	actual, loaded := mongoClients.LoadOrStore(uri, c)
	if loaded {
		_ = c.Disconnect(ctx)
		return actual.(*mongo.Client), nil
	}
	return c, nil
}

// permanentMongo reports non-retryable failures: bad namespace, BSON or
// auth errors. Network/server-selection failures stay retryable.
func permanentMongo(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	for _, s := range []string{
		"invalid namespace", "invalid collection name", "invalid database name",
		"authentication failed", "auth fails", "unauthorized", "bad auth",
	} {
		if strings.Contains(msg, s) {
			return true
		}
	}
	return false
}

func (mongoSender) Send(ctx context.Context, cfg Config, body []byte) Result {
	uri, _ := cfg.Target["uri"].(string)
	if uri == "" {
		return Result{ErrMsg: "mongo: destination needs uri"}
	}
	dbName, _ := cfg.Target["db"].(string)
	if dbName == "" {
		return Result{ErrMsg: "mongo: destination needs db"}
	}
	collName, _ := cfg.Target["collection"].(string)
	if collName == "" {
		return Result{ErrMsg: "mongo: destination needs collection"}
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	qctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cl, err := mongoClient(uri)
	if err != nil {
		if permanentMongo(err) {
			return Result{ErrMsg: "mongo: " + err.Error()}
		}
		return Result{Retry: true, ErrMsg: "mongo connect: " + err.Error()}
	}
	var payload any
	if err := json.Unmarshal(body, &payload); err != nil {
		return Result{ErrMsg: "mongo: invalid payload: " + err.Error()}
	}
	doc := bson.M{
		"_id":         cfg.EventID,
		"event_id":    cfg.EventID,
		"event_type":  cfg.EventType,
		"delivery_id": cfg.DeliveryID,
		"received_at": time.Now().UTC(),
		"payload":     payload,
	}
	filter := bson.M{"_id": cfg.EventID}
	opts := options.Replace().SetUpsert(true)
	if _, err := cl.Database(dbName).Collection(collName).ReplaceOne(qctx, filter, doc, opts); err != nil {
		if permanentMongo(err) {
			return Result{ErrMsg: "mongo: " + err.Error()}
		}
		return Result{Retry: true, ErrMsg: "mongo: " + err.Error()}
	}
	return Result{OK: true}
}
