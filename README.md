# Image Lab — AWS + Go com custo mínimo

Projeto didático para mostrar a desenvolvedores juniores uma aplicação serverless completa: frontend estático, OAuth 2.0/OIDC, API protegida por JWT, upload direto ao S3 e processamento assíncrono em Go.

O frontend usa o endereço HTTPS padrão do CloudFront (`https://d...cloudfront.net`). Não é necessário comprar domínio, criar hosted zone no Route 53 nem emitir certificado próprio.

## Arquitetura

```text
Browser
  ├─ CloudFront ── S3 privado (HTML, CSS e JavaScript)
  ├─ Cognito Hosted UI ── Authorization Code + PKCE
  ├─ HTTP API ── JWT authorizer ── Lambda Go (API)
  │                                  ├─ cria jobs/{sub}/{id}.json
  │                                  └─ assina POST/GET temporários
  └─ Presigned POST ── S3 originals/{sub}/{id}
                             │ ObjectCreated
                             ▼
                       Lambda Go (resize)
                             ├─ valida bytes, formato e pixels
                             ├─ redimensiona JPEG/PNG
                             └─ S3 resized/{sub}/{id}.{ext}
```

Não há DynamoDB: um JSON pequeno em `jobs/` guarda o estado `waiting_upload`, `processing`, `completed` ou `failed`. O `sub` validado do JWT faz parte de todas as chaves, impedindo que um usuário consulte o job de outro.

## Autenticação e refresh token

O Cognito está configurado como cliente público, sem `client_secret`, usando somente Authorization Code com PKCE. O fluxo implícito está desabilitado.

- Access token JWT: 5 minutos, mantido somente em memória.
- ID token: usado apenas para mostrar o email na interface; nunca autoriza a API.
- Refresh token: 24 horas, mantido no `sessionStorage` da aba.
- Rotação: habilitada; cada refresh devolve e substitui o refresh token anterior.
- Retry grace period: 10 segundos, para tolerar uma repetição causada por falha de rede.
- Logout: chama `/oauth2/revoke`, limpa o estado local e encerra o cookie do Hosted UI.
- API Gateway: valida assinatura, issuer, audience/client ID, expiração e scopes.
- Scopes: `image-lab-api/images.write` no POST e `image-lab-api/images.read` no GET.

O frontend serializa renovações concorrentes em uma única Promise, renova 60 segundos antes do vencimento e tenta uma única renovação/repetição após `401`.

Como o JWT é autocontido, a revogação não faz um authorizer local consultar o Cognito a cada chamada. Um access token já emitido pode continuar criptograficamente válido até seus 5 minutos expirarem; a revogação impede novas renovações da família.

Para uma SPA estática, `sessionStorage` evita persistência entre navegador e reinicializações, mas ainda é acessível a JavaScript. O projeto reduz o risco com CSP restritiva e nenhuma dependência de frontend de terceiros. Em uma aplicação de alto risco, prefira um BFF que mantenha refresh tokens em cookies `HttpOnly`, `Secure` e `SameSite`.

## Proteções de custo e abuso

- API Gateway HTTP API limitado a 2 requisições/s e burst 4.
- Reserved concurrency 2 nas duas Lambdas.
- Presigned POST válido por 2 minutos e preso a uma única chave.
- Policy do POST impõe no máximo 5 MB.
- Backend aceita apenas JPEG/PNG e confere o conteúdo real, não apenas extensão ou header.
- Imagem original limitada a 25 megapixels; saída entre 64 e 1920 px, até 4 megapixels.
- Objetos expiram em 7 dias; multipart incompleto expira em 1 dia.
- Logs expiram em 3 dias.
- Um budget envia alertas em 30%, 70% e 90% de US$ 10, ou do valor configurado.
- Buckets privados, criptografia SSE-S3 e IAM separado por Lambda.

O AWS Budget é um alerta, não um bloqueio absoluto. O throttling do API Gateway também é best effort. Ao terminar a aula, execute o destroy.

## Pré-requisitos

- Go 1.26.5. O mesmo toolchain gera os binários ARM64 enviados ao `provided.al2023`.
- OpenTofu 1.12.3.
- Node.js, usado somente para verificar a sintaxe do JavaScript.
- Credenciais AWS locais com permissão para criar os recursos demonstrados.

Confira a identidade antes do deploy:

```bash
aws sts get-caller-identity
```

## Testar e publicar

O caminho recomendado é o pipeline OIDC descrito em [`docs/github-actions.md`](docs/github-actions.md). Ele não cria ambiente `dev`: há CI sem AWS e entrega automática em push para `main` no ambiente descartável `aws-classroom`.

1. Crie a configuração local:

```bash
cp infra/terraform.tfvars.example infra/terraform.tfvars
```

2. Troque `aws_account_id` pela conta de destino e `budget_email` pelo seu email.

3. Rode os testes e valide a infraestrutura:

```bash
make test
make validate
```

4. Para executar localmente, informe o bucket de state criado pelo bootstrap, revise o plano e publique:

```bash
export TOFU_STATE_BUCKET="nome-do-bucket-de-state"
export AWS_REGION="us-east-2"
make plan
tofu -chdir=infra show image-lab.tfplan
make deploy
```

O apply imprime `frontend_url`, `api_url` e `cognito_login_url`. A distribuição CloudFront pode levar alguns minutos para ficar disponível.

5. Abra `frontend_url`, crie uma conta e confirme o código enviado por email. A conta usa o envio de email padrão do Cognito, apropriado apenas para uma demonstração pequena.

6. Ao terminar:

```bash
make destroy
```

`force_destroy` está habilitado nos dois buckets para que os arquivos da aula não impeçam a destruição.

## Estrutura do código

```text
cmd/api                 Lambda que cria upload e consulta status
cmd/resize              Lambda acionada pelo S3
internal/apihandler     Rotas, isolamento por sub e presigned POST/GET
internal/imageproc      contain/cover com Catmull-Rom
internal/job            contrato e limites dos jobs
internal/resizehandler  validação, decode, resize e persistência
web                     SPA sem framework ou dependências externas
infra                   OpenTofu para todos os recursos AWS
bootstrap               State S3 e papel GitHub OIDC criados uma unica vez
.github/workflows       CI sem AWS e entrega automatica em main
```

## Endpoints

`POST /uploads`, com scope de escrita:

```json
{
  "width": 800,
  "height": 600,
  "fit": "contain",
  "content_type": "image/jpeg"
}
```

A resposta contém `image_id`, URL e campos do Presigned POST. Depois do upload direto ao S3, consulte `GET /images/{id}` com o scope de leitura. Quando concluído, a API devolve uma URL de download válida por 2 minutos.
