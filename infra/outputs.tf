output "frontend_url" {
  description = "Endereco HTTPS fornecido pelo CloudFront; nao exige dominio proprio."
  value       = "${local.frontend_origin}/"
}

output "api_url" {
  description = "Endpoint do API Gateway HTTP API."
  value       = aws_apigatewayv2_api.images.api_endpoint
}

output "cognito_login_url" {
  description = "Dominio do Hosted UI classico do Cognito."
  value       = local.cognito_domain
}

output "images_bucket" {
  description = "Bucket privado que recebe originais, jobs e resultados."
  value       = aws_s3_bucket.images.id
}

output "cost_protections" {
  description = "Protecoes que reduzem o impacto financeiro da demonstracao."
  value = {
    api_requests_per_second     = 2
    lambda_reserved_concurrency = 2
    upload_limit_mb             = 5
    object_retention_days       = 7
    log_retention_days          = 3
    monthly_budget_usd          = var.monthly_budget_usd
  }
}
