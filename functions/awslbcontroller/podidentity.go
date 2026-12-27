package main

import (
	"k8s.io/utils/ptr"

	"github.com/crossplane/function-sdk-go/errors"
	"github.com/crossplane/function-sdk-go/resource"

	platformawsv1alpha1 "dev.upbound.io/models/io/upbound/platform/aws/v1alpha1"
)

// podIdentity gives the controller's service account its AWS access.
type podIdentity struct{ noValidate }

func (podIdentity) Build(in *input) (built, error) {
	providerConfigName := ptr.Deref(in.providerConfigName, "")
	if providerConfigName == "" {
		providerConfigName = "default"
	}
	parameters := &platformawsv1alpha1.PodIdentitySpecParameters{
		Region:             in.region,
		ProviderConfigName: ptr.To(providerConfigName),
		ManagementPolicies: policies[platformawsv1alpha1.PodIdentitySpecParametersManagementPoliciesItem](in.parameters),
		ServiceAccount: &platformawsv1alpha1.PodIdentitySpecParametersServiceAccount{
			Name:      ptr.To(controllerServiceAccount),
			Namespace: ptr.To(controllerNamespace),
		},
		InlinePolicy: &[]platformawsv1alpha1.PodIdentitySpecParametersInlinePolicyItem{{
			Name:   ptr.To("aws-lb-controller-policy"),
			Policy: ptr.To(controllerPolicy()),
		}},
	}
	if ptr.Deref(in.clusterName, "") != "" {
		parameters.ClusterName = in.clusterName
	}
	// The XR's reference and selector have the fields of the PodIdentity's, but
	// are types of their own.
	if !isEmpty(in.clusterNameRef) {
		if err := convertViaJSON(&parameters.ClusterNameRef, in.clusterNameRef); err != nil {
			return built{}, errors.Wrap(err, "cannot convert spec.parameters.clusterNameRef")
		}
	}
	if !isEmpty(in.clusterNameSelector) {
		if err := convertViaJSON(&parameters.ClusterNameSelector, in.clusterNameSelector); err != nil {
			return built{}, errors.Wrap(err, "cannot convert spec.parameters.clusterNameSelector")
		}
	}
	resources, err := toComposedResources(map[resource.Name]any{
		keyPodIdentity: &platformawsv1alpha1.PodIdentity{
			APIVersion: ptr.To(platformawsv1alpha1.PodIdentityAPIVersionawsPlatformUpboundIoV1Alpha1),
			Kind:       ptr.To(platformawsv1alpha1.PodIdentityKindPodIdentity),
			Spec:       &platformawsv1alpha1.PodIdentitySpec{Parameters: parameters},
		},
	})
	return built{resources: resources}, err
}

// isEmpty reports whether v is missing or sets no field. A field set to false or
// to an empty map counts as set.
func isEmpty[T comparable](v *T) bool {
	var zero T
	return v == nil || *v == zero
}
