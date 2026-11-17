//go:build cgo

package queue

import (
	"context"
	"fmt"
	"strings"

	"github.com/confluentinc/confluent-kafka-go/v2/kafka"
)

func NewKafkaProducer(ctx context.Context, opts *KafkaProducerOptions) (*kafka.Producer, error) {
	var linger = 5
	if opts.Linger != 0 {
		linger = opts.Linger
	}
	var cm = &kafka.ConfigMap{
		"bootstrap.servers":  strings.Join(opts.Servers, ","),
		"linger.ms":          linger,
		"enable.idempotence": true,
		"compression.type":   "zstd",
	}
	if opts.Compression != "" {
		cm.SetKey("compression.type", strings.ToLower(opts.Compression))
	}
	if opts.MessageTimeoutMs != 0 {
		cm.SetKey("message.timeout.ms", opts.MessageTimeoutMs)
	}
	if opts.RequestTimeoutMs != 0 {
		cm.SetKey("request.timeout.ms", opts.RequestTimeoutMs)
	}
	if opts.DisableIdempotence {
		cm.SetKey("acks", "1")
		cm.SetKey("enable.idempotence", false)
	}
	if opts.ClientID != "" {
		cm.SetKey("client.id", opts.ClientID)
	}
	applySecurity(cm, &opts.SecurityOptions)
	var producer *kafka.Producer
	var err error
	if producer, err = kafka.NewProducer(cm); err != nil {
		return producer, fmt.Errorf("create kafka producer: %w", err)
	}
	return producer, nil
}

func NewKafkaConsumer(ctx context.Context, opts *KafkaConsumerOptions) (*kafka.Consumer, error) {
	var cm = &kafka.ConfigMap{
		"bootstrap.servers":    strings.Join(opts.Servers, ","),
		"group.id":             opts.ConsumerGroup,
		"enable.auto.commit":   false,
		"enable.partition.eof": opts.PartitionEOF,
	}
	if opts.AutoOffsetReset != "" {
		cm.SetKey("auto.offset.reset", strings.ToLower(opts.AutoOffsetReset))
	}
	if opts.ClientID != "" {
		cm.SetKey("client.id", opts.ClientID)
	}
	applySecurity(cm, &opts.SecurityOptions)
	var consumer *kafka.Consumer
	var err error
	if consumer, err = kafka.NewConsumer(cm); err != nil {
		return consumer, fmt.Errorf("create kafka consumer: %w", err)
	}
	if err = consumer.SubscribeTopics(opts.ConsumeTopics, nil); err != nil {
		_ = consumer.Close()
		return consumer, fmt.Errorf("subscribe topics: %w", err)
	}

	return consumer, nil
}

func NewKafkaAssignConsumer(ctx context.Context, opts *KafkaAssignConsumerOptions) (*kafka.Consumer, error) {
	var cm = &kafka.ConfigMap{
		"bootstrap.servers":    strings.Join(opts.Servers, ","),
		"group.id":             opts.GroupID,
		"enable.auto.commit":   false,
		"enable.partition.eof": opts.PartitionEOF,
	}
	if opts.AutoOffsetReset != "" {
		cm.SetKey("auto.offset.reset", strings.ToLower(opts.AutoOffsetReset))
	}
	if opts.ClientID != "" {
		cm.SetKey("client.id", opts.ClientID)
	}
	applySecurity(cm, &opts.SecurityOptions)
	var consumer *kafka.Consumer
	var err error
	if consumer, err = kafka.NewConsumer(cm); err != nil {
		return consumer, fmt.Errorf("create kafka assign consumer: %w", err)
	}
	var partitions = make([]kafka.TopicPartition, 0, len(opts.Assignments))
	for _, a := range opts.Assignments {
		var offset = kafka.Offset(a.Offset)
		if a.Offset == 0 {
			offset = kafka.OffsetInvalid
		}
		partitions = append(partitions, kafka.TopicPartition{
			Topic:     &a.Topic,
			Partition: a.Partition,
			Offset:    offset,
		})
	}
	if err = consumer.Assign(partitions); err != nil {
		_ = consumer.Close()
		return consumer, fmt.Errorf("assign kafka partitions: %w", err)
	}
	return consumer, nil
}

func applySecurity(cm *kafka.ConfigMap, s *KafkaSecurityOptions) {
	if s.SecurityProtocol != "" {
		cm.SetKey("security.protocol", strings.ToUpper(s.SecurityProtocol))
	}
	if s.TLSCaLocation != "" {
		cm.SetKey("ssl.ca.location", s.TLSCaLocation)
	}
	if s.SASLMechanism != "" {
		cm.SetKey("sasl.mechanism", strings.ToUpper(s.SASLMechanism))
	}
	if s.SASLKeytabPath != "" {
		cm.SetKey("sasl.kerberos.keytab", s.SASLKeytabPath)
	}
	if s.SASLPrincipal != "" {
		cm.SetKey("sasl.kerberos.principal", s.SASLPrincipal)
	}
	if s.TLSLocation != "" {
		cm.SetKey("ssl.certificate.location", s.TLSLocation)
	}
	if s.TLSKeyLocation != "" {
		cm.SetKey("ssl.key.location", s.TLSKeyLocation)
	}
	if s.User != "" {
		cm.SetKey("sasl.username", s.User)
	}
	if s.Password != "" {
		cm.SetKey("sasl.password", s.Password)
	}
}
