#!/bin/sh
# Checks the applied messaging stack on Floci end to end: queue settings, SNS to SQS fan-out, FIFO delivery.
# Needs `make up` and `make tf-local-apply`. Uses curl because the AWS CLI 2.31 crashes on sns publish and sqs receive-message (docs/floci-support.md).
cd "$(dirname "$0")" || exit 1

endpoint=${FLOCI_ENDPOINT:-http://localhost:4566}
region=${AWS_REGION:-us-east-1}
env_file=${ENV_FILE:-messaging.env}
[ -f "$env_file" ] || { echo "FAIL $env_file missing, run make tf-local-apply"; exit 1; }
. "./$env_file"

fails=0
ok() { echo "ok   $1"; }
fail() { echo "FAIL $1"; fails=$((fails + 1)); }
aws_query() {
	svc=$1 url=$2
	shift 2
	curl -s --aws-sigv4 "aws:amz:$region:$svc" --user test:test "$url" "$@"
}
topic_arn() { eval "echo \$SNS_TOPIC_$(echo "$1" | tr 'a-z-' 'A-Z_')_ARN"; }
queue_url() { eval "echo \$SQS_$(echo "$1" | tr 'a-z-' 'A-Z_')_URL"; }
publish() { # topic body [fifo]
	arn=$(topic_arn "$1")
	aws_query sns "$endpoint" -d Action=Publish -d Version=2010-03-31 --data-urlencode "TopicArn=$arn" --data-urlencode "Message=$2" ${3:+-d MessageGroupId=g1 -d "MessageDeduplicationId=$2"} | grep -q '<MessageId>'
}
receive() { # queue body
	aws_query sqs "$(queue_url "$1")" -d Action=ReceiveMessage -d Version=2012-11-05 -d WaitTimeSeconds=5 | grep -q "<Body>$2</Body>"
}
attrs() { aws_query sqs "$(queue_url "$1")" -d Action=GetQueueAttributes -d Version=2012-11-05 -d AttributeName.1=All; }

for t in event-created event-updated payment-succeeded payment-failed booking-confirmed booking-cancelled booking-rejected user-registered user-updated; do
	[ -n "$(topic_arn $t)" ] && ok "env has topic $t" || fail "env lacks SNS topic $t"
done
for q in booking-inventory-q search-index-q booking-payments-q payment-refunds-q notification-q; do
	[ -n "$(queue_url $q)" ] && ok "env has queue $q" || fail "env lacks SQS queue $q"
done
[ "$fails" -eq 0 ] || exit 1

for q in booking-inventory-q search-index-q booking-payments-q payment-refunds-q notification-q; do
	a=$(attrs "$q")
	for want in '<Name>VisibilityTimeout</Name><Value>60</Value>' '<Name>ReceiveMessageWaitTimeSeconds</Name><Value>20</Value>' '<Name>MessageRetentionPeriod</Name><Value>1209600</Value>' 'maxReceiveCount&quot;:5'; do
		echo "$a" | grep -qF "$want" && ok "$q $want" || fail "$q lacks $want"
	done
	echo "$a" | grep -q "deadLetterTargetArn&quot;:&quot;[^&]*:$q-dlq" && ok "$q redrives to $q-dlq" || fail "$q does not redrive to its own DLQ"
done

id=$$
publish event-created "created-$id" && ok "publish event-created" || fail "publish event-created"
receive booking-inventory-q "created-$id" && ok "event-created -> booking-inventory-q" || fail "event-created did not reach booking-inventory-q"
receive search-index-q "created-$id" && ok "event-created -> search-index-q" || fail "event-created did not reach search-index-q"

publish booking-rejected "rejected-$id" fifo && ok "publish booking-rejected (FIFO)" || fail "publish booking-rejected"
receive payment-refunds-q "rejected-$id" && ok "booking-rejected -> payment-refunds-q (raw body)" || fail "booking-rejected did not reach payment-refunds-q"

[ "$fails" -eq 0 ] && echo "all checks passed" || { echo "$fails check(s) failed"; exit 1; }
