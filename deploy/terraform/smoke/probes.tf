# One resource per service we plan to use. run.sh applies each alone with -target and records the result.

resource "aws_cloudfront_distribution" "probe" {
  enabled             = true
  wait_for_deployment = false
  origin {
    domain_name = aws_s3_bucket.core.bucket_regional_domain_name
    origin_id   = "s3"
  }
  default_cache_behavior {
    target_origin_id       = "s3"
    viewer_protocol_policy = "redirect-to-https"
    allowed_methods        = ["GET", "HEAD"]
    cached_methods         = ["GET", "HEAD"]
    cache_policy_id        = "4135ea2d-6df8-44a3-9df3-4b5a84be39ad" # AWS managed CachingDisabled
  }
  restrictions {
    geo_restriction {
      restriction_type = "none"
    }
  }
  viewer_certificate {
    cloudfront_default_certificate = true
  }
}

resource "aws_vpc" "probe" {
  cidr_block = "10.0.0.0/16"
}

resource "aws_subnet" "probe" {
  count             = 2
  vpc_id            = aws_vpc.probe.id
  cidr_block        = "10.0.${count.index}.0/24"
  availability_zone = "${var.region}${["a", "b"][count.index]}"
}

resource "aws_lb" "probe" {
  name               = "${var.prefix}-alb"
  load_balancer_type = "application"
  subnets            = aws_subnet.probe[*].id
  timeouts {
    create = var.probe_timeout
    delete = var.probe_timeout
  }
}

resource "aws_ecs_cluster" "probe" {
  name = "${var.prefix}-cluster"
}

resource "aws_db_instance" "probe" {
  identifier          = "${var.prefix}-db"
  engine              = "postgres"
  engine_version      = "16"
  instance_class      = "db.t3.micro"
  allocated_storage   = 20
  db_name             = "smoke"
  username            = "smoke"
  password            = var.db_password
  skip_final_snapshot = true
  timeouts {
    create = var.probe_timeout
    delete = var.probe_timeout
  }
}

resource "aws_elasticache_cluster" "probe" {
  cluster_id           = "${var.prefix}-redis"
  engine               = "redis"
  node_type            = "cache.t3.micro"
  num_cache_nodes      = 1
  parameter_group_name = "default.redis7"
  timeouts {
    create = var.probe_timeout
    delete = var.probe_timeout
  }
}

resource "aws_opensearch_domain" "probe" {
  domain_name    = "${var.prefix}-search"
  engine_version = "OpenSearch_2.13"
  cluster_config {
    instance_type = "t3.small.search"
  }
  ebs_options {
    ebs_enabled = true
    volume_size = 10
  }
  timeouts {
    create = var.probe_timeout
    delete = var.probe_timeout
  }
}

resource "aws_ses_email_identity" "probe" {
  email = var.ses_email
}
