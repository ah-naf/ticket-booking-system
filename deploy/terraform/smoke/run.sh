#!/bin/sh
# Applies the core resources and one probe per AWS service on Floci, then prints a result table.
# Real AWS: SMOKE_ENDPOINT= ./run.sh   (export AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY first; creates billable resources, then destroys them).
# Subset: SMOKE_PROBES="ecs ses" ./run.sh
cd "$(dirname "$0")" || exit 1

endpoint=${SMOKE_ENDPOINT-http://localhost:4566}
probes=${SMOKE_PROBES:-cloudfront alb ecs rds elasticache opensearch ses}
export TF_VAR_endpoint=$endpoint
export TF_VAR_db_password=${SMOKE_DB_PASSWORD:-$(head -c 12 /dev/urandom | base32 | tr -d =)}
region=${AWS_REGION:-us-east-1}
export TF_VAR_region=$region
if [ -n "$endpoint" ]; then
	export AWS_ACCESS_KEY_ID=test AWS_SECRET_ACCESS_KEY=test
	sns_url=$endpoint
else
	sns_url=https://sns.$region.amazonaws.com/
fi

# The AWS CLI (2.31, Python 3.14) crashes on sns publish and sqs receive-message, so the delivery check calls the query API with curl.
aws_query() {
	svc=$1 url=$2
	shift 2
	curl -s --aws-sigv4 "aws:amz:$region:$svc" --user "$AWS_ACCESS_KEY_ID:$AWS_SECRET_ACCESS_KEY" \
		${AWS_SESSION_TOKEN:+-H "x-amz-security-token: $AWS_SESSION_TOKEN"} "$url" "$@"
}

out=$(mktemp)
table=$(mktemp)
trap 'terraform destroy -auto-approve -input=false -no-color >/dev/null 2>&1; rm -f "$out" "$table"' EXIT

row() { printf '%-28s %-8s %s\n' "$1" "$2" "$3" >>"$table"; }
tf() { terraform "$@" -input=false -no-color >"$out" 2>&1; }
error() { grep -m1 -A1 '^Error' "$out" | tr '\n' ' ' | sed 's/│//g; s/  */ /g'; }

tf init || { cat "$out"; exit 1; }

core="-target=aws_s3_bucket.core -target=aws_sns_topic_subscription.core"
if tf apply -auto-approve $core; then
	row "core: s3, sqs, sns, subscription" APPLIED ""
	queue=$(terraform output -raw queue_url)
	topic=$(terraform output -raw topic_arn)
	if aws_query sns "$sns_url" -d Action=Publish -d Version=2010-03-31 --data-urlencode "TopicArn=$topic" -d Message=smoke | grep -q '<MessageId>' &&
		aws_query sqs "$queue" -d Action=ReceiveMessage -d Version=2012-11-05 -d WaitTimeSeconds=5 | grep -q '<Body>smoke</Body>'; then
		row "core: sns -> sqs delivery" WORKS ""
	else
		row "core: sns -> sqs delivery" FAILED "message published to the topic did not arrive in the queue"
	fi
else
	row "core: s3, sqs, sns, subscription" FAILED "$(error)"
fi

for p in $probes; do
	case $p in
	cloudfront) target=aws_cloudfront_distribution.probe ;;
	alb) target=aws_lb.probe ;;
	ecs) target=aws_ecs_cluster.probe ;;
	rds) target=aws_db_instance.probe ;;
	elasticache) target=aws_elasticache_cluster.probe ;;
	opensearch) target=aws_opensearch_domain.probe ;;
	ses) target=aws_ses_email_identity.probe ;;
	*) row "$p" SKIPPED "unknown probe"; continue ;;
	esac
	if tf apply -auto-approve -target=$target; then
		row "$p" APPLIED ""
	else
		row "$p" FAILED "$(error)"
	fi
	tf destroy -auto-approve -target=$target
done

echo
printf '%-28s %-8s %s\n' RESOURCE RESULT DETAIL
cat "$table"
