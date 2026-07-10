variable "aws_account_id" {
  description = "ID de 12 digitos da conta AWS de destino."
  type        = string

  validation {
    condition     = can(regex("^[0-9]{12}$", var.aws_account_id))
    error_message = "aws_account_id deve conter exatamente 12 digitos."
  }
}

variable "aws_region" {
  description = "Regiao da aplicacao e do bucket de estado."
  type        = string
  default     = "us-east-2"
}

variable "project_name" {
  description = "Mesmo project_name usado pela aplicacao."
  type        = string
  default     = "aws-go-image-lab"
}

variable "github_owner" {
  description = "Usuario ou organizacao proprietaria do repositorio."
  type        = string
}

variable "github_repository" {
  description = "Nome do repositorio, sem o owner."
  type        = string
}

variable "github_environment" {
  description = "GitHub Environment protegido que pode assumir o papel."
  type        = string
  default     = "aws-classroom"
}

locals {
  state_bucket_name = "${var.project_name}-tfstate-${var.aws_account_id}-${var.aws_region}"
  state_key         = "${var.project_name}/terraform.tfstate"
  role_name         = "${var.project_name}-github-deploy"
  # A aplicacao usa random_id com 4 bytes (8 hexadecimais). Alguns recursos
  # usam so o prefixo (ex.: log group do API Gateway); outros acrescentam
  # sufixo (-api, -frontend). O padrao nao alcanca o role ou o state.
  application_resource_pattern = "${var.project_name}-????????*"
}

data "aws_partition" "current" {}
