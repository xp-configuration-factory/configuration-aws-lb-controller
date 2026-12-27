package main

import (
	"cmp"

	"k8s.io/utils/ptr"

	metav1 "dev.upbound.io/models/io/k8s/meta/v1"
	metav1alpha1 "dev.upbound.io/models/io/upbound/dev/meta/v1alpha1"
)

// A testCase renders one XR and expects the three resources, the status and, with three references on the XR, no fourth
// resource.
type testCase struct {
	name string

	// The XR is either the file at xrPath or made of the other three.
	xrPath     string
	xrName     string // the test's name if empty; with xrPath, the name in the file
	namespace  string // "default" if empty
	parameters object

	observed []object

	podIdentity object
	release     object
	status      object // what the function writes on the XR
}

func (c testCase) build() metav1alpha1.CompositionTest {
	xrName := cmp.Or(c.xrName, c.name)
	expected := []object{
		{
			"apiVersion": platformAPIVersion,
			"kind":       "AWSLBController",
			"metadata":   object{"name": xrName},
			"spec":       object{"crossplane": object{"(length(resourceRefs))": 3}},
			"status":     exactlyWithConditions(c.status),
		},
		named(c.podIdentity, xrName, c.observed),
		named(c.release, xrName, c.observed),
		named(usage(), xrName, c.observed),
	}
	test := metav1alpha1.CompositionTest{
		APIVersion: ptr.To(metav1alpha1.CompositionTestAPIVersionmetaDevUpboundIoV1Alpha1),
		Kind:       ptr.To(metav1alpha1.CompositionTestKindCompositionTest),
		Metadata:   &metav1.ObjectMeta{Name: ptr.To(c.name)},
		Spec: &metav1alpha1.CompositionTestSpec{
			CompositionPath: ptr.To("apis/awslbcontrollers/composition.yaml"),
			XrdPath:         ptr.To("apis/awslbcontrollers/definition.yaml"),
			AssertResources: &expected,
			TimeoutSeconds:  ptr.To(60),
			Validate:        ptr.To(false),
		},
	}
	if len(c.observed) > 0 {
		test.Spec.ObservedResources = &c.observed
	}
	if c.xrPath != "" {
		test.Spec.XrPath = ptr.To(c.xrPath)
		return test
	}
	test.Spec.Xr = &object{
		"apiVersion": platformAPIVersion,
		"kind":       "AWSLBController",
		"metadata":   object{"name": xrName, "namespace": cmp.Or(c.namespace, "default")},
		"spec":       object{"parameters": c.parameters},
	}
	return test
}
