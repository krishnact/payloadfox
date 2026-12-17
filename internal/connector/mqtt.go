package connector

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	paho "github.com/eclipse/paho.mqtt.golang"
)

// MQTTSender publishes payloads to an MQTT topic (PRD §5.14 messaging).
// target_config: {"url":"tcp://127.0.0.1:1883","topic":"pf/events/{{event_type}}",
// "qos":1,"retained":false,"client_id":"","username":"","password":""}.
// Only url and topic are required; {{placeholders}} resolve via RenderSubject.
// QoS defaults to 1 (at-least-once, matching delivery semantics); qos must be
// 0, 1, or 2. retained defaults to false (retained event streams would leak
// one tenant's last payload to later subscribers of the topic).
type mqttSender struct{}

func init() { Register("mqtt", mqttSender{}) }

var mqttConns sync.Map // key -> paho.Client

type mqttConf struct {
	broker   string
	topic    string
	qos      byte
	retained bool
	clientID string
	username string
	password string
	connKey  string
}

func parseMQTTTarget(target map[string]any) (mqttConf, error) {
	var c mqttConf
	u, _ := target["url"].(string)
	if strings.TrimSpace(u) == "" {
		return c, fmt.Errorf("mqtt: target.url is required")
	}
	pu, err := url.Parse(u)
	if err != nil || pu.Host == "" {
		return c, fmt.Errorf("mqtt: invalid target.url")
	}
	if pu.Scheme != "" && pu.Scheme != "tcp" && pu.Scheme != "mqtt" {
		return c, fmt.Errorf("mqtt: unsupported scheme %q (want tcp:// or mqtt://)", pu.Scheme)
	}
	topic, _ := target["topic"].(string)
	if strings.TrimSpace(topic) == "" {
		return c, fmt.Errorf("mqtt: target.topic is required")
	}
	qos := 1
	switch v := target["qos"].(type) {
	case nil:
	case float64:
		qos = int(v)
	case int:
		qos = v
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil {
			return c, fmt.Errorf("mqtt: invalid qos")
		}
		qos = n
	default:
		return c, fmt.Errorf("mqtt: invalid qos")
	}
	if qos < 0 || qos > 2 {
		return c, fmt.Errorf("mqtt: qos must be 0, 1, or 2")
	}
	if q, ok := authField(target, "client_id"); ok {
		c.clientID = q
	}
	if u2, ok := authField(target, "username"); ok {
		c.username = u2
	}
	if p, ok := authField(target, "password"); ok {
		c.password = p
	}
	c.broker = u
	c.topic = topic
	c.qos = byte(qos)
	if r, ok := target["retained"].(bool); ok {
		c.retained = r
	}
	c.connKey = u + "\x00" + c.clientID + "\x00" + c.username
	return c, nil
}

func authField(target map[string]any, key string) (string, bool) {
	if s, ok := target[key].(string); ok && s != "" {
		return s, true
	}
	if auth, ok := target["auth"].(map[string]any); ok {
		if s, ok := auth[key].(string); ok && s != "" {
			return s, true
		}
	}
	return "", false
}

func mqttClient(c mqttConf, timeout time.Duration) (paho.Client, error) {
	if cl, ok := mqttConns.Load(c.connKey); ok {
		client := cl.(paho.Client)
		if client.IsConnected() {
			return client, nil
		}
		mqttConns.Delete(c.connKey)
	}
	opts := paho.NewClientOptions().
		AddBroker(c.broker).
		SetConnectTimeout(timeout).
		SetAutoReconnect(true).
		SetMaxReconnectInterval(30 * time.Second)
	if c.clientID != "" {
		opts.SetClientID(c.clientID)
	}
	if c.username != "" {
		opts.SetUsername(c.username)
	}
	if c.password != "" {
		opts.SetPassword(c.password)
	}
	client := paho.NewClient(opts)
	tok := client.Connect()
	if !tok.WaitTimeout(timeout) {
		return nil, fmt.Errorf("mqtt: connect timeout")
	}
	if err := tok.Error(); err != nil {
		return nil, fmt.Errorf("mqtt: connect: %w", err)
	}
	actual, _ := mqttConns.LoadOrStore(c.connKey, client)
	return actual.(paho.Client), nil
}

// Send publishes the raw body to the rendered topic.
func (mqttSender) Send(ctx context.Context, cfg Config, body []byte) Result {
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	conf, err := parseMQTTTarget(cfg.Target)
	if err != nil {
		return Result{ErrMsg: err.Error()} // bad config: permanent
	}
	vars := map[string]string{
		"event_id":    cfg.EventID,
		"event_type":  cfg.EventType,
		"delivery_id": cfg.DeliveryID,
	}
	var payload map[string]any
	if json.Unmarshal(body, &payload) == nil {
		for k, v := range payload {
			if s, ok := v.(string); ok {
				vars[k] = s
			}
		}
	}
	topic, err := RenderSubject(conf.topic, vars)
	if err != nil {
		return Result{ErrMsg: "mqtt: " + err.Error()} // permanent
	}
	client, err := mqttClient(conf, timeout)
	if err != nil {
		return Result{Retry: true, ErrMsg: err.Error()}
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	tok := client.Publish(topic, conf.qos, conf.retained, body)
	select {
	case <-ctx.Done():
		return Result{Retry: true, ErrMsg: "mqtt: publish timeout"}
	case <-tok.Done():
		if err := tok.Error(); err != nil {
			return Result{Retry: true, ErrMsg: "mqtt: publish: " + err.Error()}
		}
	}
	return Result{OK: true}
}
