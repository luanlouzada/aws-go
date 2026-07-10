variable "aws_region" {
  description = "Regiao em que os recursos regionais serao criados."
  type        = string
  default     = "us-east-2"
}

variable "aws_account_id" {
  description = "Conta AWS permitida. Evita aplicar acidentalmente em outra conta; vazio desabilita a trava local."
  type        = string
  default     = ""

  validation {
    condition     = var.aws_account_id == "" || can(regex("^[0-9]{12}$", var.aws_account_id))
    error_message = "aws_account_id deve estar vazio ou conter exatamente 12 digitos."
  }
}

variable "project_name" {
  description = "Prefixo curto usado nos nomes dos recursos."
  type        = string
  default     = "aws-go-image-lab"

  validation {
    condition     = can(regex("^[a-z][a-z0-9-]{2,30}$", var.project_name))
    error_message = "project_name deve comecar com letra minuscula e conter apenas letras, numeros e hifens."
  }
}

variable "budget_email" {
  description = "Email que recebera alertas em 30%, 70% e 90% do budget."
  type        = string
  sensitive   = true

  validation {
    condition     = can(regex("^[^@[:space:]]+@[^@[:space:]]+\\.[^@[:space:]]+$", var.budget_email))
    error_message = "Informe um email valido para os alertas de custo."
  }
}

variable "monthly_budget_usd" {
  description = "Budget mensal, em dolares. O budget alerta, mas nao bloqueia consumo."
  type        = number
  default     = 10

  validation {
    condition     = var.monthly_budget_usd >= 1
    error_message = "monthly_budget_usd deve ser pelo menos 1."
  }
}

variable "tags" {
  description = "Tags adicionais para os recursos AWS."
  type        = map(string)
  default = {
    Environment = "classroom"
  }
}

locals {
  resource_prefix = "${var.project_name}-${random_id.suffix.hex}"
  # Cognito rejeita dominios com a palavra reservada "aws".
  cognito_domain_prefix = "imagelab-${random_id.suffix.hex}"
  frontend_origin       = "https://${aws_cloudfront_distribution.frontend.domain_name}"
  cognito_domain        = "https://${aws_cognito_user_pool_domain.auth.domain}.auth.${var.aws_region}.amazoncognito.com"
  api_read_scope        = "${aws_cognito_resource_server.images.identifier}/images.read"
  api_write_scope       = "${aws_cognito_resource_server.images.identifier}/images.write"
}

resource "random_id" "suffix" {
  byte_length = 4
}

data "aws_caller_identity" "current" {}
