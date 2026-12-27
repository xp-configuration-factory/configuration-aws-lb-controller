package main

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/go-cmp/cmp"
	"google.golang.org/protobuf/testing/protocmp"

	"github.com/crossplane/function-sdk-go/logging"
	fnv1 "github.com/crossplane/function-sdk-go/proto/v1"
	"github.com/crossplane/function-sdk-go/resource"
)

// The composition tests cover what each parameter and each observed state
// renders. These cover what they can't reach: an XR without the XRD's defaults,
// fatal results, and what earlier pipeline steps desire.

func mustResource(t *testing.T, v any) *fnv1.Resource {
	t.Helper()
	bs, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return &fnv1.Resource{Resource: resource.MustStructJSON(string(bs))}
}

func xr(t *testing.T, spec map[string]any) *fnv1.Resource {
	t.Helper()
	return mustResource(t, map[string]any{
		"apiVersion": "aws.platform.upbound.io/v1alpha1",
		"kind":       "AWSLBController",
		"metadata":   map[string]any{"name": "ingress", "namespace": "team-a"},
		"spec":       spec,
	})
}

// bareSpec has only what the function needs. The XRD would default the region
// and the chart.
func bareSpec() map[string]any {
	return map[string]any{"parameters": map[string]any{"helm": map[string]any{"chart": map[string]any{}}}}
}

func run(t *testing.T, req *fnv1.RunFunctionRequest) *fnv1.RunFunctionResponse {
	t.Helper()
	rsp, err := (&Function{log: logging.NewNopLogger()}).RunFunction(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	return rsp
}

func fatals(rsp *fnv1.RunFunctionResponse) []string {
	var msgs []string
	for _, r := range rsp.GetResults() {
		if r.GetSeverity() == fnv1.Severity_SEVERITY_FATAL {
			msgs = append(msgs, r.GetMessage())
		}
	}
	return msgs
}

// What the XR doesn't have is left out, and readiness is left to a later step.
func TestBareSpec(t *testing.T) {
	rsp := run(t, &fnv1.RunFunctionRequest{Observed: &fnv1.State{Composite: xr(t, bareSpec())}})
	if r := rsp.GetResults(); len(r) != 0 {
		t.Fatalf("results: want none, got %v", r)
	}
	want := map[string]map[string]any{
		"podidentity": {
			"apiVersion": "aws.platform.upbound.io/v1alpha1",
			"kind":       "PodIdentity",
			"spec": map[string]any{"parameters": map[string]any{
				"providerConfigName": "default",
				"serviceAccount":     map[string]any{"name": "aws-load-balancer-controller", "namespace": "kube-system"},
				"inlinePolicy":       []any{map[string]any{"name": "aws-lb-controller-policy", "policy": controllerPolicy()}},
			}},
		},
		"helmrelease": {
			"apiVersion": "helm.m.crossplane.io/v1beta1",
			"kind":       "Release",
			"metadata":   map[string]any{"annotations": map[string]any{"crossplane.io/external-name": "helmrelease"}},
			"spec": map[string]any{
				"managementPolicies": []any{"*"},
				"rollbackLimit":      float64(3),
				"forProvider": map[string]any{
					"chart":     map[string]any{},
					"namespace": "kube-system",
					"values": map[string]any{
						"replicaCount":   float64(0),
						"serviceAccount": map[string]any{"name": "aws-load-balancer-controller"},
					},
				},
			},
		},
		"usage-eks-by-awslbcontroller": {
			"apiVersion": "protection.crossplane.io/v1beta1",
			"kind":       "Usage",
			"spec": map[string]any{
				"replayDeletion": true,
				"by": map[string]any{
					"apiVersion":       "helm.m.crossplane.io/v1beta1",
					"kind":             "Release",
					"resourceSelector": map[string]any{"matchControllerRef": true},
				},
				"of": map[string]any{
					"apiVersion":       "aws.platform.upbound.io/v1alpha1",
					"kind":             "EKS",
					"resourceSelector": map[string]any{"matchLabels": map[string]any{"platform.upbound.io/deletion-ordering": "enabled"}},
				},
			},
		},
	}
	got := map[string]map[string]any{}
	for name, r := range rsp.GetDesired().GetResources() {
		got[name] = r.GetResource().AsMap()
		if r.GetReady() != fnv1.Ready_READY_UNSPECIFIED {
			t.Errorf("%s: readiness is set, want it left to a later step", name)
		}
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("composed resources (-want +got):\n%s", diff)
	}
	if status, ok := rsp.GetDesired().GetComposite().GetResource().AsMap()["status"]; ok {
		t.Errorf("status: want none, got %v", status)
	}
}

// Nothing is composed from an incomplete XR, and what earlier steps desire
// stays as it was.
func TestMissingParameters(t *testing.T) {
	cases := map[string]struct {
		spec map[string]any
		want string
	}{
		"Parameters": {map[string]any{}, "required but not set: spec.parameters"},
		"Helm":       {map[string]any{"parameters": map[string]any{"region": "eu-central-1"}}, "required but not set: spec.parameters.helm"},
		"Chart":      {map[string]any{"parameters": map[string]any{"helm": map[string]any{}}}, "required but not set: spec.parameters.helm.chart"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			earlier := &fnv1.State{Resources: map[string]*fnv1.Resource{
				"earlier": mustResource(t, map[string]any{"apiVersion": "v1", "kind": "ConfigMap"}),
			}}
			rsp := run(t, &fnv1.RunFunctionRequest{Observed: &fnv1.State{Composite: xr(t, tc.spec)}, Desired: earlier})
			if diff := cmp.Diff([]string{tc.want}, fatals(rsp)); diff != "" {
				t.Errorf("fatal results (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(earlier, rsp.GetDesired(), protocmp.Transform()); diff != "" {
				t.Errorf("desired state (-want +got):\n%s", diff)
			}
		})
	}
}

// What earlier pipeline steps desire is added to, never replaced.
func TestEarlierStepsAreKept(t *testing.T) {
	rsp := run(t, &fnv1.RunFunctionRequest{
		Observed: &fnv1.State{
			Composite: xr(t, bareSpec()),
			Resources: map[string]*fnv1.Resource{
				"podidentity": mustResource(t, map[string]any{"status": map[string]any{
					"podIdentity": map[string]any{"clusterName": "blue", "roleArn": "arn:role"},
				}}),
			},
		},
		Desired: &fnv1.State{
			Composite: mustResource(t, map[string]any{"status": map[string]any{"earlier": "kept"}}),
			Resources: map[string]*fnv1.Resource{"earlier": mustResource(t, map[string]any{"apiVersion": "v1", "kind": "ConfigMap"})},
		},
	})
	if f := fatals(rsp); len(f) != 0 {
		t.Fatalf("fatal results: %q", f)
	}
	for _, name := range []string{"earlier", "podidentity", "helmrelease", "usage-eks-by-awslbcontroller"} {
		if _, ok := rsp.GetDesired().GetResources()[name]; !ok {
			t.Errorf("%s isn't desired", name)
		}
	}
	want := map[string]any{"earlier": "kept", "clusterName": "blue", "roleArn": "arn:role"}
	if diff := cmp.Diff(want, rsp.GetDesired().GetComposite().GetResource().AsMap()["status"]); diff != "" {
		t.Errorf("status (-want +got):\n%s", diff)
	}
}

func TestSameResourceTwiceIsAnError(t *testing.T) {
	_, err := compose(&input{parameters: &parameters{}}, []component{clusterUsage{}, clusterUsage{}}, nil)
	want := "more than one component builds the resource usage-eks-by-awslbcontroller"
	if err == nil || err.Error() != want {
		t.Errorf("error: want %q, got %v", want, err)
	}
}
