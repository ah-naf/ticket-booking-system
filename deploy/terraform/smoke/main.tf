terraform {
  required_version = ">= 1.5"
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 5.0"
    }
  }
}

variable "endpoint" {
  description = "AWS emulator URL (Floci). Set to \"\" to use a real AWS account with the normal credential chain."
  type        = string
  default     = "http://localhost:4566"
}

variable "region" {
  type    = string
  default = "us-east-1"
}

variable "prefix" {
  type    = string
  default = "tb-smoke"
}

variable "db_password" {
  type      = string
  sensitive = true
}

variable "probe_timeout" {
  description = "How long a probe may take to become ready. Real AWS needs about 60m for RDS and OpenSearch."
  type        = string
  default     = "3m"
}

variable "ses_email" {
  type    = string
  default = "smoke@example.com"
}

locals {
  emulated = var.endpoint != ""
}

provider "aws" {
  region     = var.region
  access_key = local.emulated ? "test" : null
  secret_key = local.emulated ? "test" : null

  skip_credentials_validation = local.emulated
  skip_metadata_api_check     = local.emulated
  skip_requesting_account_id  = local.emulated
  s3_use_path_style           = local.emulated

  dynamic "endpoints" {
    for_each = local.emulated ? [1] : []
    content {
      s3          = var.endpoint
      sqs         = var.endpoint
      sns         = var.endpoint
      sts         = var.endpoint
      iam         = var.endpoint
      ec2         = var.endpoint
      cloudfront  = var.endpoint
      elbv2       = var.endpoint
      ecs         = var.endpoint
      rds         = var.endpoint
      elasticache = var.endpoint
      opensearch  = var.endpoint
      ses         = var.endpoint
    }
  }
}

# Core: bucket, queue, topic, and a topic-to-queue subscription.

resource "aws_s3_bucket" "core" {
  bucket_prefix = "${var.prefix}-"
  force_destroy = true
}

resource "aws_sqs_queue" "core" {
  name = "${var.prefix}-queue"
}

resource "aws_sns_topic" "core" {
  name = "${var.prefix}-topic"
}

resource "aws_sqs_queue_policy" "core" {
  queue_url = aws_sqs_queue.core.id
  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect    = "Allow"
      Principal = { Service = "sns.amazonaws.com" }
      Action    = "sqs:SendMessage"
      Resource  = aws_sqs_queue.core.arn
      Condition = { ArnEquals = { "aws:SourceArn" = aws_sns_topic.core.arn } }
    }]
  })
}

resource "aws_sns_topic_subscription" "core" {
  topic_arn            = aws_sns_topic.core.arn
  protocol             = "sqs"
  endpoint             = aws_sqs_queue.core.arn
  raw_message_delivery = true
  depends_on           = [aws_sqs_queue_policy.core]
}

output "queue_url" {
  value = aws_sqs_queue.core.id
}

output "topic_arn" {
  value = aws_sns_topic.core.arn
}
