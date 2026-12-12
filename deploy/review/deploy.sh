#!/bin/sh
# Deploys the review plane to Cloud Run. It scales to zero, so it costs nothing
# while nobody uses it; the database is an external Postgres (Neon or similar),
# so pairings and runs survive the instance stopping.
#
#   PROJECT=my-project DATABASE_URL=postgresql://... ./deploy/review/deploy.sh
#   PROJECT=my-project ./deploy/review/deploy.sh          update
#   PROJECT=my-project ./deploy/review/deploy.sh down     delete the service
#
# DATABASE_URL (a dedicated, empty database) and PAIRING_CODE are read on the
# first deploy only; later deploys keep the stored secrets. Optional: REGION
# (us-west1), ACCOUNT (gcloud account).
set -eu
cd "$(dirname "$0")/../.."
: "${PROJECT:?set PROJECT to the Google Cloud project id}"
REGION=${REGION:-us-west1}
SERVICE=tandemesh-review
SA=$SERVICE@$PROJECT.iam.gserviceaccount.com
IMAGE=$REGION-docker.pkg.dev/$PROJECT/tandemesh/review:latest

g() { gcloud --project "$PROJECT" ${ACCOUNT:+--account "$ACCOUNT"} --quiet "$@"; }

if [ "${1:-}" = down ]; then
  g run services delete "$SERVICE" --region "$REGION"
  echo "Deleted $SERVICE. Its secrets and database remain for the next review."
  exit
fi

g services enable run.googleapis.com cloudbuild.googleapis.com artifactregistry.googleapis.com \
  secretmanager.googleapis.com >/dev/null

g artifacts repositories describe tandemesh --location "$REGION" >/dev/null 2>&1 ||
  g artifacts repositories create tandemesh --location "$REGION" --repository-format docker
g iam service-accounts describe "$SA" >/dev/null 2>&1 ||
  g iam service-accounts create "$SERVICE" --display-name "Tandemesh review plane"

secret() { # name, value used only when the secret does not exist yet
  if ! g secrets describe "$SERVICE-$1" >/dev/null 2>&1; then
    printf %s "$2" | g secrets create "$SERVICE-$1" --data-file - >/dev/null
  fi
  g secrets add-iam-policy-binding "$SERVICE-$1" --member "serviceAccount:$SA" \
    --role roles/secretmanager.secretAccessor >/dev/null
}
g secrets describe "$SERVICE-db" >/dev/null 2>&1 || : "${DATABASE_URL:?set DATABASE_URL on the first deploy}"
secret db "${DATABASE_URL:-}"
secret join-token "$(openssl rand -hex 24)"
secret master-key "$(openssl rand -hex 32)"
secret local-token "$(openssl rand -hex 24)"
secret pairing-code "${PAIRING_CODE:-$(openssl rand -hex 4 | tr a-f A-F | sed 's/./&-/4')}"

g builds submit --config deploy/review/cloudbuild.yaml --ignore-file deploy/review/.gcloudignore \
  --substitutions "_IMAGE=$IMAGE" .

# One instance at most: each instance starts its own agentd, and the demo
# needs exactly one machine.
# CPU stays allocated while the instance runs, because agentd and the seed
# loop work between requests; with no minimum the instance still stops about
# 15 minutes after the last request, and costs nothing until the next one.
g run deploy "$SERVICE" --region "$REGION" --image "$IMAGE" --service-account "$SA" \
  --allow-unauthenticated --min-instances 0 --max-instances 1 --cpu 1 --memory 512Mi \
  --no-cpu-throttling --timeout 3600 \
  --set-env-vars "TANDEMESH_USER=reviewer,TANDEMESH_LEASE_TTL=24h,TANDEMESH_RUN_TIMEOUT=720h" \
  --set-secrets "TANDEMESH_DB_PATH=$SERVICE-db:latest,TANDEMESH_JOIN_TOKEN=$SERVICE-join-token:latest,TANDEMESH_MASTER_KEY=$SERVICE-master-key:latest,TANDEMESH_LOCAL_TOKEN=$SERVICE-local-token:latest,TANDEMESH_MOBILE_PAIRING_CODE=$SERVICE-pairing-code:latest"

echo "Pairing code: $(g secrets versions access latest --secret "$SERVICE-pairing-code")"
g run services describe "$SERVICE" --region "$REGION" --format 'value(status.url)'
