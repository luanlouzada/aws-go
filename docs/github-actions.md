# GitHub Actions, OIDC e estado remoto

O repositório tem dois workflows:

- `CI`: executa em pull requests e pushes para `main`, sem acessar a AWS.
- `AWS delivery`: em push para `main` faz `apply` automaticamente; também pode ser disparado manualmente com `plan`, `apply` ou `destroy`. Usa o GitHub Environment `aws-classroom`.

As Actions são fixadas por SHA completo. O workflow de entrega usa OIDC para receber credenciais STS temporárias; não crie secrets `AWS_ACCESS_KEY_ID` ou `AWS_SECRET_ACCESS_KEY`.

## 1. Bootstrap único na AWS

O diretório `bootstrap/` cria:

- bucket S3 privado, criptografado e versionado para o state;
- lock nativo do S3, sem DynamoDB;
- provider OIDC do GitHub;
- papel de deploy restrito ao repositório, environment e arquivo de workflow;
- policy de provisionamento sem `AdministratorAccess`.

Configure e aplique uma vez com credenciais administrativas locais:

```bash
cp bootstrap/terraform.tfvars.example bootstrap/terraform.tfvars
tofu -chdir=bootstrap init
tofu -chdir=bootstrap plan
tofu -chdir=bootstrap apply
tofu -chdir=bootstrap output
```

O state do bootstrap fica local e é ignorado pelo Git. Guarde-o em armazenamento seguro. Ele administra somente a confiança do CI e o bucket do state; não precisa executar em cada aula.

Se a conta já possui o provider `token.actions.githubusercontent.com`, importe-o em vez de tentar criar outro:

```bash
tofu -chdir=bootstrap import aws_iam_openid_connect_provider.github \
  arn:aws:iam::AWS_ACCOUNT_ID:oidc-provider/token.actions.githubusercontent.com
```

## 2. GitHub Environment

Crie o Environment `aws-classroom` em **Settings → Environments**.

Recomendações:

- permita deploy somente a partir de `main`;
- para o apply automático no push funcionar sem espera, **não** configure required reviewers;
- não permita bypass das regras de proteção;
- mantenha secrets apenas nesse Environment.

A trust policy exige simultaneamente:

- audience `sts.amazonaws.com`;
- repositório exato;
- Environment `aws-classroom`;
- workflow `.github/workflows/delivery.yml` vindo de `main`.

## 3. Variables e secret

Adicione ao Environment `aws-classroom`:

| Tipo | Nome | Exemplo | Obrigatório |
|---|---|---|---|
| Variable | `AWS_ACCOUNT_ID` | `123456789012` | sim |
| Variable | `AWS_REGION` | `us-east-2` | sim |
| Variable | `AWS_DEPLOY_ROLE_ARN` | output `aws_deploy_role_arn` | sim |
| Variable | `TOFU_STATE_BUCKET` | output `tofu_state_bucket` | sim |
| Secret | `BUDGET_EMAIL` | `voce@example.com` | sim |
| Variable | `TOFU_STATE_KEY` | `aws-go-image-lab/terraform.tfstate` | não |
| Variable | `PROJECT_NAME` | `aws-go-image-lab` | não |
| Variable | `MONTHLY_BUDGET_USD` | `10` | não |

`GITHUB_TOKEN` e o token OIDC são fornecidos automaticamente pelo GitHub. Nenhuma variável de autenticação AWS permanente deve ser injetada.

As Lambdas também não precisam de secrets: o OpenTofu injeta apenas `IMAGES_BUCKET`, cujo valor é o nome do bucket criado no próprio apply. As credenciais AWS das funções vêm dos seus papéis IAM temporários.

## 4. Executar

Todo push em `main` dispara `AWS delivery` com `apply` (plan + apply do mesmo arquivo).

Para operações manuais, em **Actions → AWS delivery → Run workflow**:

- `plan`: somente mostra as mudanças;
- `apply`: produz o plan e aplica exatamente aquele arquivo;
- `destroy`: exige também marcar `confirm_destroy`.

O state é criptografado no S3 e usa `use_lockfile=true`. A fila `concurrency` impede dois applies/destroys simultâneos.

## Escopo IAM

Os papéis de runtime são mais restritos do que o papel de deploy:

- API Lambda: grava apenas `originals/*` e `jobs/*`, lê `jobs/*` e `resized/*`, e escreve no próprio log group.
- Resize Lambda: lê `originals/*` e `jobs/*`, grava `resized/*` e `jobs/*`, apaga somente originais rejeitados, e escreve no próprio log group.
- Nenhuma Lambda pode listar buckets, administrar IAM, Cognito, CloudFront ou API Gateway.
- `iam:PassRole` no papel do GitHub aceita somente papéis do projeto e somente quando passados ao serviço Lambda.
- State access está preso ao bucket e à chave do projeto.

O papel de deploy precisa criar recursos cujos IDs são definidos pela AWS. Por isso CloudFront, Cognito e API Gateway têm alguns resources `*` ou escopos regionais, mas as ações continuam enumeradas e o papel não recebe `AdministratorAccess`.
