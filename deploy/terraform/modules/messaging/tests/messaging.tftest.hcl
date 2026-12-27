mock_provider "aws" {
  mock_resource "aws_sns_topic" {
    defaults = { arn = "arn:aws:sns:us-east-1:000000000000:mock" }
  }
  mock_resource "aws_sqs_queue" {
    defaults = { arn = "arn:aws:sqs:us-east-1:000000000000:mock", url = "http://localhost:4566/000000000000/mock" }
  }
}

run "topics" {
  command = apply

  assert {
    condition = toset(keys(aws_sns_topic.this)) == toset([
      "event-created", "event-updated",
      "payment-succeeded", "payment-failed",
      "booking-confirmed", "booking-cancelled", "booking-rejected",
      "user-registered", "user-updated",
    ])
    error_message = "topic set differs from docs/contracts.md"
  }

  assert {
    condition = alltrue([
      for k, t in aws_sns_topic.this :
      startswith(k, "event-") ? (!t.fifo_topic && t.name == k) : (t.fifo_topic && t.name == "${k}.fifo")
    ])
    error_message = "event-* topics must be standard, all others FIFO with a .fifo name suffix"
  }
}

run "queues" {
  command = apply

  assert {
    condition = toset(keys(aws_sqs_queue.this)) == toset([
      "booking-inventory-q", "search-index-q", "booking-payments-q", "payment-refunds-q", "notification-q",
    ])
    error_message = "queue set differs from docs/contracts.md"
  }

  assert {
    condition     = toset(keys(aws_sqs_queue.dlq)) == toset(keys(aws_sqs_queue.this))
    error_message = "every queue needs exactly one DLQ"
  }

  assert {
    condition = alltrue([
      for k, q in aws_sqs_queue.this :
      endswith(k, "-q") && (startswith(k, "booking-inventory") || startswith(k, "search-index") ? !q.fifo_queue && q.name == k : q.fifo_queue && q.name == "${k}.fifo")
    ])
    error_message = "inventory and search queues must be standard, the other three FIFO with a .fifo name suffix"
  }

  assert {
    condition = alltrue([
      for k, q in aws_sqs_queue.this :
      q.visibility_timeout_seconds == 60 && q.receive_wait_time_seconds == 20 && q.message_retention_seconds == 1209600
    ])
    error_message = "queues need visibility 60 s, long polling 20 s, retention 14 days"
  }

  assert {
    condition = alltrue([
      for k, d in aws_sqs_queue.dlq :
      d.message_retention_seconds == 1209600 && d.fifo_queue == aws_sqs_queue.this[k].fifo_queue && d.name == replace(aws_sqs_queue.this[k].name, "/(\\.fifo)?$/", "-dlq$1")
    ])
    error_message = "DLQ must be named <queue>-dlq (before any .fifo suffix), match its queue's type, and keep messages 14 days"
  }

  assert {
    condition = alltrue([
      for k, q in aws_sqs_queue.this :
      jsondecode(q.redrive_policy).maxReceiveCount == 5 && jsondecode(q.redrive_policy).deadLetterTargetArn != ""
    ])
    error_message = "each queue needs a redrive policy with maxReceiveCount 5 (the mock gives every DLQ the same ARN, so which DLQ is checked by verify.sh)"
  }
}

run "subscriptions" {
  command = apply

  assert {
    condition = toset(keys(aws_sns_topic_subscription.this)) == toset([
      "event-created:booking-inventory-q", "event-updated:booking-inventory-q",
      "event-created:search-index-q", "event-updated:search-index-q",
      "payment-succeeded:booking-payments-q", "payment-failed:booking-payments-q",
      "booking-rejected:payment-refunds-q",
      "booking-confirmed:notification-q", "booking-cancelled:notification-q", "payment-failed:notification-q",
      "user-registered:notification-q", "user-updated:notification-q",
    ])
    error_message = "subscriptions differ from the table in ARCHITECTURE.md"
  }

  assert {
    condition     = alltrue([for k, s in aws_sns_topic_subscription.this : s.protocol == "sqs" && s.raw_message_delivery])
    error_message = "every subscription must use raw message delivery"
  }
}

run "outputs" {
  command = apply

  assert {
    condition     = toset(keys(output.topic_arns)) == toset(keys(aws_sns_topic.this)) && toset(keys(output.queue_urls)) == toset(keys(aws_sqs_queue.this))
    error_message = "outputs are keyed by the logical name, without .fifo"
  }
}
