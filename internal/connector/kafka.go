package connector

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/sasl/plain"
	"github.com/twmb/franz-go/pkg/sasl/scram"
)

// KafkaSender publishes payloads to Kafka topics (PRD §5.14).
// target_config: {"brokers":"127.0.0.1:9092","topic":"pf.events.{{event_type}}",
// "username":"","password":"","mechanism":"plain|scram-sha-256|scram-sha-512"}.
// Only brokers and topic are required; {{placeholders}} resolve against the
// event context and top-level string fields of the payload.
type kafkaSender struct{}

func init() { Register("kafka", kafkaSender{}) }

var kafkaClients sync.Map // key -> *kgo.Client

// errInvalidConfig marks configuration errors that retries cannot fix.
var errInvalidConfig = fmt.Errorf("invalid kafka config")

func invalidConfig(format string, args ...any) error {
	return fmt.Errorf("%w: %s", errInvalidConfig, fmt.Sprintf(format, args...))
}

func kafkaClient(target map[string]any) (*kgo.Client, error) {
	brokers, _ := target["brokers"].(string)
	if brokers == "" {
		return nil, invalidConfig("kafka destination needs brokers")
	}
	key := brokers
	user, _ := target["username"].(string)
	pass, _ := target["password"].(string)
	mech, _ := target["mechanism"].(string)
	if mech == "" {
		mech = "plain"
	}
	key += "\x00" + user + "\x00" + mech
	if c, ok := kafkaClients.Load(key); ok {
		return c.(*kgo.Client), nil
	}
	seeds := strings.Split(brokers, ",")
	opts := []kgo.Opt{
		kgo.SeedBrokers(seeds...),
		kgo.RequiredAcks(kgo.AllISRAcks()),
		kgo.ProducerBatchCompression(kgo.NoCompression()),
		kgo.DialTimeout(5 * time.Second),
	}
	if user != "" {
		switch mech {
		case "plain":
			opts = append(opts, kgo.SASL(plain.Auth{User: user, Pass: pass}.AsMechanism()))
		case "scram-sha-256":
			opts = append(opts, kgo.SASL(scram.Auth{User: user, Pass: pass}.AsSha256Mechanism()))
		case "scram-sha-512":
			opts = append(opts, kgo.SASL(scram.Auth{User: user, Pass: pass}.AsSha512Mechanism()))
		default:
			return nil, invalidConfig("unknown kafka sasl mechanism %q", mech)
		}
	}
	cl, err := kgo.NewClient(opts...)
	if err != nil {
		return nil, err
	}
	if err := cl.Ping(context.Background()); err != nil {
		cl.Close()
		return nil, err
	}
	actual, loaded := kafkaClients.LoadOrStore(key, cl)
	if loaded {
		cl.Close()
		return actual.(*kgo.Client), nil
	}
	return cl, nil
}

func (kafkaSender) Send(ctx context.Context, cfg Config, body []byte) Result {
	topicTmpl, _ := cfg.Target["topic"].(string)
	if topicTmpl == "" {
		return Result{ErrMsg: "kafka destination needs topic"}
	}
	var payloadDoc map[string]any
	_ = json.Unmarshal(body, &payloadDoc)
	if payloadDoc == nil {
		payloadDoc = map[string]any{}
	}
	topic, err := RenderSubject(topicTmpl, SubjectVars(cfg.EventType, cfg.DeliveryID, payloadDoc))
	if err != nil {
		return Result{ErrMsg: "kafka topic: " + err.Error()}
	}
	cl, err := kafkaClient(cfg.Target)
	if err != nil {
		if errors.Is(err, errInvalidConfig) {
			return Result{ErrMsg: "kafka: " + err.Error()}
		}
		return Result{Retry: true, ErrMsg: "kafka connect: " + err.Error()}
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	rec := &kgo.Record{Topic: topic, Value: body}
	rec.Headers = []kgo.RecordHeader{
		{Key: "X-PayloadFox-Event-ID", Value: []byte(cfg.EventID)},
		{Key: "X-PayloadFox-Delivery-ID", Value: []byte(cfg.DeliveryID)},
	}
	for k, v := range cfg.Headers {
		rec.Headers = append(rec.Headers, kgo.RecordHeader{Key: k, Value: []byte(v)})
	}
	results := cl.ProduceSync(ctx, rec)
	for _, r := range results {
		if r.Err != nil {
			return Result{Retry: true, ErrMsg: "kafka produce: " + r.Err.Error()}
		}
	}
	return Result{OK: true}
}
