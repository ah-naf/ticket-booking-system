terraform {
  required_version = ">= 1.7"
  required_providers {
    aws = { source = "hashicorp/aws", version = "~> 5.0" }
  }
}

variable "endpoint" {
  type    = string
  default = "http://localhost:4566"
}

provider "aws" {
  region                      = "us-east-1"
  access_key                  = "test"
  secret_key                  = "test"
  skip_credentials_validation = true
  skip_metadata_api_check     = true
  skip_requesting_account_id  = true
  endpoints {
    sns = var.endpoint
    sqs = var.endpoint
  }
}

module "messaging" {
  source = "../../modules/messaging"
}

output "env_file" {
  value = join("\n", concat(
    [for k, v in module.messaging.topic_arns : "SNS_TOPIC_${upper(replace(k, "-", "_"))}_ARN=${v}"],
    [for k, v in module.messaging.queue_urls : "SQS_${upper(replace(k, "-", "_"))}_URL=${v}"],
    [""],
  ))
}