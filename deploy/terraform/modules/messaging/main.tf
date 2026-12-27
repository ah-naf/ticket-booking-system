terraform {
  required_version = ">= 1.7"
  required_providers {
    aws = {
      source = "hashicorp/aws", version = "~> 5.0"
    }
  }
}

locals {
  topics = {
    "event-created"     = false, "event-updated" = false,
    "payment-succeeded" = true, "payment-failed" = true,
    "booking-confirmed" = true, "booking-cancelled" = true, "booking-rejected" = true,
    "user-registered"   = true, "user-updated" = true,
  }
  queues = {
    "booking-inventory-q" = { fifo = false, topics = ["event-created", "event-updated"] }
    "search-index-q"      = { fifo = false, topics = ["event-created", "event-updated"] }
    "booking-payments-q"  = { fifo = true, topics = ["payment-succeeded", "payment-failed"] }
    "payment-refunds-q"   = { fifo = true, topics = ["booking-rejected"] }
    "notification-q"      = { fifo = true, topics = ["booking-confirmed", "booking-cancelled", "payment-failed", "user-registered", "user-updated"] }
  }
  subscriptions = merge([for q, c in local.queues : { for t in c.topics : "${t}:${q}" => { topic = t, queue = q } }]...)
}

resource "aws_sns_topic" "this" {
  for_each   = local.topics
  name       = each.value ? "${each.key}.fifo" : each.key
  fifo_topic = each.value
}

resource "aws_sqs_queue" "dlq" {
  for_each                  = local.queues
  name                      = each.value.fifo ? "${each.key}-dlq.fifo" : "${each.key}-dlq"
  fifo_queue                = each.value.fifo
  message_retention_seconds = 1209600
}

resource "aws_sqs_queue" "this" {
  for_each                   = local.queues
  name                       = each.value.fifo ? "${each.key}.fifo" : each.key
  fifo_queue                 = each.value.fifo
  message_retention_seconds  = 1209600
  visibility_timeout_seconds = 60
  receive_wait_time_seconds  = 20
  redrive_policy = jsonencode({
    deadLetterTargetArn = aws_sqs_queue.dlq[each.key].arn
    maxReceiveCount     = 5
  })
}

resource "aws_sqs_queue_policy" "this" {
  for_each  = local.queues
  queue_url = aws_sqs_queue.this[each.key].id
  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect    = "Allow"
      Principal = { Service = "sns.amazonaws.com" }
      Action    = "sqs:SendMessage"
      Resource  = aws_sqs_queue.this[each.key].arn
      Condition = { ArnEquals = { "aws:SourceArn" = [for t in each.value.topics : aws_sns_topic.this[t].arn] } }
    }]
  })
}

resource "aws_sns_topic_subscription" "this" {
  for_each             = local.subscriptions
  topic_arn            = aws_sns_topic.this[each.value.topic].arn
  protocol             = "sqs"
  endpoint             = aws_sqs_queue.this[each.value.queue].arn
  raw_message_delivery = true
  depends_on           = [aws_sqs_queue_policy.this]
}

output "topic_arns" { value = { for k, t in aws_sns_topic.this : k => t.arn } }
output "queue_urls" { value = { for k, q in aws_sqs_queue.this : k => q.url } }