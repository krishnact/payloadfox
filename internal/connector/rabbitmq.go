package connector

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

// RabbitMQSender publishes payloads to a RabbitMQ exchange/routing key
// (PRD §5.14). target_config: {"url":"amqp://user:pass@127.0.0.1:5672/",
// "exchange":"" (default exchange), "routing_key":"pf.events.{{event_type}}",
// "declare_queue":true}.
// With the default exchange, declare_queue ensures the named queue exists
// (durable, non-exclusive, non-autodelete); set it false when topology is
// managed elsewhere. {{placeholders}} resolve as in the NATS connector.
type rabbitSender struct{}

func init() { Register("rabbitmq", rabbitSender{}) }

var rabbitConns sync.Map // url -> *amqp.Connection

func rabbitDial(url string) (*amqp.Connection, error) {
	if url == "" {
		return nil, fmt.Errorf("rabbitmq destination needs url")
	}
	if c, ok := rabbitConns.Load(url); ok {
		conn := c.(*amqp.Connection)
		if !conn.IsClosed() {
			return conn, nil
		}
		rabbitConns.Delete(url)
	}
	done := make(chan struct{})
	var conn *amqp.Connection
	var err error
	go func() {
		defer close(done)
		conn, err = amqp.Dial(url)
	}()
	timer := time.NewTimer(10 * time.Second)
	defer timer.Stop()
	select {
	case <-done:
		if err != nil {
			return nil, err
		}
	case <-timer.C:
		return nil, fmt.Errorf("rabbitmq dial timeout")
	}
	actual, loaded := rabbitConns.LoadOrStore(url, conn)
	if loaded {
		_ = conn.Close()
		return actual.(*amqp.Connection), nil
	}
	return conn, nil
}

func (rabbitSender) Send(ctx context.Context, cfg Config, body []byte) Result {
	url, _ := cfg.Target["url"].(string)
	if url == "" {
		return Result{ErrMsg: "invalid rabbitmq config: needs url"}
	}
	keyTmpl, _ := cfg.Target["routing_key"].(string)
	if keyTmpl == "" {
		return Result{ErrMsg: "invalid rabbitmq config: needs routing_key"}
	}
	var payloadDoc map[string]any
	_ = json.Unmarshal(body, &payloadDoc)
	if payloadDoc == nil {
		payloadDoc = map[string]any{}
	}
	routingKey, err := RenderSubject(keyTmpl, SubjectVars(cfg.EventType, cfg.DeliveryID, payloadDoc))
	if err != nil {
		return Result{ErrMsg: "rabbitmq routing_key: " + err.Error()}
	}
	exchange, _ := cfg.Target["exchange"].(string)
	conn, err := rabbitDial(url)
	if err != nil {
		return Result{Retry: true, ErrMsg: "rabbitmq dial: " + err.Error()}
	}
	ch, err := conn.Channel()
	if err != nil {
		return Result{Retry: true, ErrMsg: "rabbitmq channel: " + err.Error()}
	}
	defer ch.Close()
	if declare, _ := cfg.Target["declare_queue"].(bool); declare || cfg.Target["declare_queue"] == nil {
		if exchange == "" {
			if _, err := ch.QueueDeclare(routingKey, true, false, false, false, nil); err != nil {
				return Result{Retry: true, ErrMsg: "rabbitmq declare: " + err.Error()}
			}
		}
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	hdrs := amqp.Table{}
	for k, v := range cfg.Headers {
		hdrs[k] = v
	}
	hdrs["X-PayloadFox-Event-ID"] = cfg.EventID
	hdrs["X-PayloadFox-Delivery-ID"] = cfg.DeliveryID
	err = ch.PublishWithContext(reqCtx, exchange, routingKey, false, false, amqp.Publishing{
		ContentType:  "application/json",
		DeliveryMode: amqp.Persistent,
		Timestamp:    time.Now(),
		Headers:      hdrs,
		Body:         body,
	})
	if err != nil {
		return Result{Retry: true, ErrMsg: "rabbitmq publish: " + err.Error()}
	}
	return Result{OK: true}
}
