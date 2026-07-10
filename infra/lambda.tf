data "archive_file" "api" {
  type        = "zip"
  source_file = "${path.module}/../build/api/bootstrap"
  output_path = "${path.module}/../build/api.zip"
}

data "archive_file" "resize" {
  type        = "zip"
  source_file = "${path.module}/../build/resize/bootstrap"
  output_path = "${path.module}/../build/resize.zip"
}

data "aws_iam_policy_document" "lambda_assume" {
  statement {
    actions = ["sts:AssumeRole"]

    principals {
      type        = "Service"
      identifiers = ["lambda.amazonaws.com"]
    }
  }
}

resource "aws_iam_role" "api" {
  name               = "${local.resource_prefix}-api"
  assume_role_policy = data.aws_iam_policy_document.lambda_assume.json
}

resource "aws_iam_role" "resize" {
  name               = "${local.resource_prefix}-resize"
  assume_role_policy = data.aws_iam_policy_document.lambda_assume.json
}

data "aws_iam_policy_document" "api" {
  statement {
    sid = "WriteOriginalsForPresignedPost"
    actions = [
      "s3:PutObject"
    ]
    resources = ["${aws_s3_bucket.images.arn}/originals/*"]
  }

  statement {
    sid = "ReadAndWriteJobs"
    actions = [
      "s3:GetObject",
      "s3:PutObject"
    ]
    resources = ["${aws_s3_bucket.images.arn}/jobs/*"]
  }

  statement {
    sid       = "PresignCompletedImages"
    actions   = ["s3:GetObject"]
    resources = ["${aws_s3_bucket.images.arn}/resized/*"]
  }

  statement {
    sid = "WriteLogs"
    actions = [
      "logs:CreateLogStream",
      "logs:PutLogEvents"
    ]
    resources = ["${aws_cloudwatch_log_group.api.arn}:*"]
  }
}

resource "aws_iam_role_policy" "api" {
  name   = "least-privilege"
  role   = aws_iam_role.api.id
  policy = data.aws_iam_policy_document.api.json
}

data "aws_iam_policy_document" "resize" {
  statement {
    sid = "ReadInputsAndJobs"
    actions = [
      "s3:GetObject"
    ]
    resources = [
      "${aws_s3_bucket.images.arn}/originals/*",
      "${aws_s3_bucket.images.arn}/jobs/*"
    ]
  }

  statement {
    sid = "WriteResultsAndJobs"
    actions = [
      "s3:PutObject"
    ]
    resources = [
      "${aws_s3_bucket.images.arn}/resized/*",
      "${aws_s3_bucket.images.arn}/jobs/*"
    ]
  }

  statement {
    sid       = "DeleteRejectedInputs"
    actions   = ["s3:DeleteObject"]
    resources = ["${aws_s3_bucket.images.arn}/originals/*"]
  }

  statement {
    sid = "WriteLogs"
    actions = [
      "logs:CreateLogStream",
      "logs:PutLogEvents"
    ]
    resources = ["${aws_cloudwatch_log_group.resize.arn}:*"]
  }
}

resource "aws_iam_role_policy" "resize" {
  name   = "least-privilege"
  role   = aws_iam_role.resize.id
  policy = data.aws_iam_policy_document.resize.json
}

resource "aws_cloudwatch_log_group" "api" {
  name              = "/aws/lambda/${local.resource_prefix}-api"
  retention_in_days = 3
}

resource "aws_cloudwatch_log_group" "resize" {
  name              = "/aws/lambda/${local.resource_prefix}-resize"
  retention_in_days = 3
}

resource "aws_lambda_function" "api" {
  function_name = "${local.resource_prefix}-api"
  role          = aws_iam_role.api.arn
  filename      = data.archive_file.api.output_path
  handler       = "bootstrap"
  runtime       = "provided.al2023"
  architectures = ["arm64"]

  source_code_hash               = data.archive_file.api.output_base64sha256
  memory_size                    = 128
  timeout                        = 10
  reserved_concurrent_executions = 2

  environment {
    variables = {
      IMAGES_BUCKET = aws_s3_bucket.images.id
    }
  }

  depends_on = [
    aws_cloudwatch_log_group.api,
    aws_iam_role_policy.api
  ]
}

resource "aws_lambda_function" "resize" {
  function_name = "${local.resource_prefix}-resize"
  role          = aws_iam_role.resize.arn
  filename      = data.archive_file.resize.output_path
  handler       = "bootstrap"
  runtime       = "provided.al2023"
  architectures = ["arm64"]

  source_code_hash               = data.archive_file.resize.output_base64sha256
  memory_size                    = 512
  timeout                        = 30
  reserved_concurrent_executions = 2

  environment {
    variables = {
      IMAGES_BUCKET = aws_s3_bucket.images.id
    }
  }

  depends_on = [
    aws_cloudwatch_log_group.resize,
    aws_iam_role_policy.resize
  ]
}

resource "aws_lambda_permission" "s3_resize" {
  statement_id   = "AllowS3Invoke"
  action         = "lambda:InvokeFunction"
  function_name  = aws_lambda_function.resize.function_name
  principal      = "s3.amazonaws.com"
  source_arn     = aws_s3_bucket.images.arn
  source_account = data.aws_caller_identity.current.account_id
}
