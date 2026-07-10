output "aws_account_id" {
  value = var.aws_account_id
}

output "aws_region" {
  value = var.aws_region
}

output "aws_deploy_role_arn" {
  value = aws_iam_role.github_deploy.arn
}

output "tofu_state_bucket" {
  value = aws_s3_bucket.state.id
}

output "tofu_state_key" {
  value = local.state_key
}

output "github_environment" {
  value = var.github_environment
}
