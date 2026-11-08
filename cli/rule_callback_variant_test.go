package cli

import (
	"context"
	"errors"
	"testing"
)

func TestAcceptedCustomRuleCallbackVariantsAndResultIdentity(t *testing.T) {
	t.Parallel()
	checkPayload := prepareCustomRulePayload("check", ruleCallbackCheck, func(context.Context, any, Dependencies) (ruleCallbackResult, error) {
		return ruleCheckResult(false), nil
	})
	check, ok := checkPayload.(customCheckPayload)
	if !ok || check.callback == nil {
		t.Fatalf("accepted Check retained flattened callback variant: %T", checkPayload)
	}
	checkDefinition := acceptCustomRuleDefinition(customRuleDefinitionInput{
		Payload: checkPayload,
	})
	checkResult, err := checkDefinition.Evaluate(context.Background(), nil, Dependencies{})
	if err != nil {
		t.Fatalf("Check evaluation failed: %v", err)
	}
	if result, ok := checkResult.(ruleCheckResult); !ok || bool(result) {
		t.Fatalf("Check false result lost its type: %T/%v", checkResult, checkResult)
	}
	origins := []uint32{1, 2}
	validatePayload := prepareCustomRulePayload("validate", ruleCallbackValidate, func(context.Context, any, Dependencies) (ruleCallbackResult, error) {
		return ruleValidateResult{{
			Kind:    ruleViolationConflict,
			Origins: origins,
		}}, nil
	})
	validate, ok := validatePayload.(customValidatePayload)
	if !ok || validate.callback == nil {
		t.Fatalf("accepted Validate retained flattened callback variant: %T", validatePayload)
	}
	validateDefinition := acceptCustomRuleDefinition(customRuleDefinitionInput{
		Payload: validatePayload,
	})
	validation, err := validateDefinition.Evaluate(context.Background(), nil, Dependencies{})
	if err != nil {
		t.Fatalf("Validate evaluation failed: %v", err)
	}
	violations, ok := validation.(ruleValidateResult)
	if !ok || len(violations) != 1 || violations[0].Kind != ruleViolationConflict {
		t.Fatalf("Validate result lost its ordered violation: %T/%v", validation, validation)
	}
	origins[0] = 9
	if violations[0].Origins[0] != 1 {
		t.Fatal("accepted Validate output aliases callback origins")
	}
	failure := errors.New("callback failure")
	failedPayload := prepareCustomRulePayload("failed", ruleCallbackValidate, func(context.Context, any, Dependencies) (ruleCallbackResult, error) {
		return ruleValidateResult{{Kind: ruleViolationInvalid}}, failure
	})
	failedDefinition := acceptCustomRuleDefinition(customRuleDefinitionInput{
		Payload: failedPayload,
	})
	_, err = failedDefinition.Evaluate(context.Background(), nil, Dependencies{})
	if !errors.Is(err, failure) {
		t.Fatalf("callback error identity lost: %v", err)
	}
	if prepareCustomRulePayload("bad", ruleCallbackNone, func(context.Context, any, Dependencies) (ruleCallbackResult, error) {
		return ruleCheckResult(true), nil
	}) != nil {
		t.Fatal("invalid callback kind yielded accepted payload")
	}
}
