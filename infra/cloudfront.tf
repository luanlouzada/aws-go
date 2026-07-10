resource "aws_cloudfront_origin_access_control" "frontend" {
  name                              = "${local.resource_prefix}-frontend"
  description                       = "Acesso privado do CloudFront ao bucket do frontend"
  origin_access_control_origin_type = "s3"
  signing_behavior                  = "always"
  signing_protocol                  = "sigv4"
}

resource "aws_cloudfront_cache_policy" "frontend" {
  name        = "${local.resource_prefix}-short-cache"
  comment     = "Cache curto para facilitar as atualizacoes durante a aula"
  default_ttl = 60
  max_ttl     = 3600
  min_ttl     = 0

  parameters_in_cache_key_and_forwarded_to_origin {
    cookies_config {
      cookie_behavior = "none"
    }
    headers_config {
      header_behavior = "none"
    }
    query_strings_config {
      query_string_behavior = "none"
    }
    enable_accept_encoding_brotli = true
    enable_accept_encoding_gzip   = true
  }
}

resource "aws_cloudfront_response_headers_policy" "security" {
  name    = "${local.resource_prefix}-security"
  comment = "Cabecalhos de seguranca do frontend sem scripts de terceiros"

  security_headers_config {
    content_security_policy {
      content_security_policy = join(" ", [
        "default-src 'self';",
        "base-uri 'none';",
        "object-src 'none';",
        "frame-ancestors 'none';",
        "script-src 'self';",
        "style-src 'self';",
        "connect-src 'self' https://*.auth.${var.aws_region}.amazoncognito.com https://*.execute-api.${var.aws_region}.amazonaws.com https://*.s3.${var.aws_region}.amazonaws.com https://*.s3.amazonaws.com;",
        "img-src 'self' data: blob: https://*.s3.${var.aws_region}.amazonaws.com https://*.s3.amazonaws.com;",
        "form-action 'self' https://*.s3.${var.aws_region}.amazonaws.com https://*.s3.amazonaws.com;"
      ])
      override = true
    }

    content_type_options {
      override = true
    }

    frame_options {
      frame_option = "DENY"
      override     = true
    }

    referrer_policy {
      referrer_policy = "strict-origin-when-cross-origin"
      override        = true
    }

    strict_transport_security {
      access_control_max_age_sec = 31536000
      include_subdomains         = true
      override                   = true
      preload                    = false
    }
  }
}

resource "aws_cloudfront_distribution" "frontend" {
  enabled             = true
  is_ipv6_enabled     = true
  comment             = "${var.project_name} frontend"
  default_root_object = "index.html"
  price_class         = "PriceClass_100"

  origin {
    domain_name              = aws_s3_bucket.frontend.bucket_regional_domain_name
    origin_id                = "frontend-s3"
    origin_access_control_id = aws_cloudfront_origin_access_control.frontend.id
  }

  default_cache_behavior {
    allowed_methods            = ["GET", "HEAD", "OPTIONS"]
    cached_methods             = ["GET", "HEAD"]
    target_origin_id           = "frontend-s3"
    viewer_protocol_policy     = "redirect-to-https"
    compress                   = true
    cache_policy_id            = aws_cloudfront_cache_policy.frontend.id
    response_headers_policy_id = aws_cloudfront_response_headers_policy.security.id
  }

  custom_error_response {
    error_code            = 403
    response_code         = 200
    response_page_path    = "/index.html"
    error_caching_min_ttl = 0
  }

  custom_error_response {
    error_code            = 404
    response_code         = 200
    response_page_path    = "/index.html"
    error_caching_min_ttl = 0
  }

  restrictions {
    geo_restriction {
      restriction_type = "none"
    }
  }

  viewer_certificate {
    cloudfront_default_certificate = true
    minimum_protocol_version       = "TLSv1.2_2021"
  }
}

data "aws_iam_policy_document" "frontend_bucket" {
  statement {
    sid     = "AllowCloudFrontReadOnly"
    actions = ["s3:GetObject"]
    resources = [
      "${aws_s3_bucket.frontend.arn}/*"
    ]

    principals {
      type        = "Service"
      identifiers = ["cloudfront.amazonaws.com"]
    }

    condition {
      test     = "StringEquals"
      variable = "AWS:SourceArn"
      values   = [aws_cloudfront_distribution.frontend.arn]
    }
  }
}

resource "aws_s3_bucket_policy" "frontend" {
  bucket = aws_s3_bucket.frontend.id
  policy = data.aws_iam_policy_document.frontend_bucket.json
}

locals {
  frontend_files = {
    "index.html" = {
      source       = "${path.module}/../web/index.html"
      content_type = "text/html; charset=utf-8"
      cache        = "no-cache, no-store, must-revalidate"
    }
    "app.js" = {
      source       = "${path.module}/../web/app.js"
      content_type = "application/javascript; charset=utf-8"
      cache        = "public, max-age=60"
    }
    "styles.css" = {
      source       = "${path.module}/../web/styles.css"
      content_type = "text/css; charset=utf-8"
      cache        = "public, max-age=60"
    }
  }
}

resource "aws_s3_object" "frontend" {
  for_each = local.frontend_files

  bucket        = aws_s3_bucket.frontend.id
  key           = each.key
  source        = each.value.source
  source_hash   = filemd5(each.value.source)
  content_type  = each.value.content_type
  cache_control = each.value.cache
}

resource "aws_s3_object" "config" {
  bucket = aws_s3_bucket.frontend.id
  key    = "config.js"
  content = templatefile("${path.module}/../web/config.js.tftpl", {
    config_json = jsonencode({
      apiBaseUrl  = aws_apigatewayv2_api.images.api_endpoint
      authDomain  = local.cognito_domain
      clientId    = aws_cognito_user_pool_client.frontend.id
      redirectUri = "${local.frontend_origin}/callback"
      logoutUri   = "${local.frontend_origin}/"
      scopes      = ["openid", "email", local.api_read_scope, local.api_write_scope]
    })
  })
  content_type  = "application/javascript; charset=utf-8"
  cache_control = "no-cache, no-store, must-revalidate"
}
