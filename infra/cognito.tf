resource "aws_cognito_user_pool" "users" {
  name                = "${local.resource_prefix}-users"
  user_pool_tier      = "LITE"
  deletion_protection = "INACTIVE"

  username_attributes      = ["email"]
  auto_verified_attributes = ["email"]
  mfa_configuration        = "OPTIONAL"

  username_configuration {
    case_sensitive = false
  }

  password_policy {
    minimum_length                   = 12
    require_lowercase                = true
    require_numbers                  = true
    require_symbols                  = true
    require_uppercase                = true
    temporary_password_validity_days = 1
  }

  software_token_mfa_configuration {
    enabled = true
  }

  account_recovery_setting {
    recovery_mechanism {
      name     = "verified_email"
      priority = 1
    }
  }

  admin_create_user_config {
    allow_admin_create_user_only = false
  }

  user_attribute_update_settings {
    attributes_require_verification_before_update = ["email"]
  }

  email_configuration {
    email_sending_account = "COGNITO_DEFAULT"
  }

  verification_message_template {
    default_email_option = "CONFIRM_WITH_CODE"
    email_subject        = "Seu codigo do Image Lab"
    email_message        = "Seu codigo de verificacao e {####}."
  }
}

resource "aws_cognito_resource_server" "images" {
  identifier   = "image-lab-api"
  name         = "Image Lab API"
  user_pool_id = aws_cognito_user_pool.users.id

  scope {
    scope_name        = "images.read"
    scope_description = "Consultar o status e baixar as proprias imagens"
  }

  scope {
    scope_name        = "images.write"
    scope_description = "Criar uploads e redimensionar as proprias imagens"
  }
}

resource "aws_cognito_user_pool_client" "frontend" {
  name         = "${local.resource_prefix}-spa"
  user_pool_id = aws_cognito_user_pool.users.id

  generate_secret                      = false
  allowed_oauth_flows_user_pool_client = true
  allowed_oauth_flows                  = ["code"]
  allowed_oauth_scopes                 = ["openid", "email", local.api_read_scope, local.api_write_scope]
  supported_identity_providers         = ["COGNITO"]

  callback_urls = ["${local.frontend_origin}/callback"]
  logout_urls   = ["${local.frontend_origin}/"]

  access_token_validity  = 5
  id_token_validity      = 5
  refresh_token_validity = 1

  token_validity_units {
    access_token  = "minutes"
    id_token      = "minutes"
    refresh_token = "days"
  }

  refresh_token_rotation {
    feature                    = "ENABLED"
    retry_grace_period_seconds = 10
  }

  explicit_auth_flows = ["ALLOW_USER_SRP_AUTH"]

  enable_token_revocation       = true
  prevent_user_existence_errors = "ENABLED"
}

resource "aws_cognito_user_pool_domain" "auth" {
  domain                = local.cognito_domain_prefix
  user_pool_id          = aws_cognito_user_pool.users.id
  managed_login_version = 1
}
