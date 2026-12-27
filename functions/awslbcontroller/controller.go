package main

import (
	"k8s.io/utils/ptr"

	"github.com/crossplane/function-sdk-go/errors"
	"github.com/crossplane/function-sdk-go/resource"

	helmv1beta1 "dev.upbound.io/models/io/crossplane/m/helm/v1beta1"
	metav1 "dev.upbound.io/models/io/k8s/meta/v1"
)

// controller installs the AWS Load Balancer Controller into the cluster. It
// waits for nothing: until the pod identity reports the cluster's name, which the
// chart requires, the installation fails and is retried.
type controller struct{}

func (controller) Validate(in *input) error {
	if in.helm == nil {
		return errors.New("required but not set: spec.parameters.helm")
	}
	if in.helm.Chart == nil {
		return errors.New("required but not set: spec.parameters.helm.chart")
	}
	return nil
}

func (controller) Build(in *input) (built, error) {
	// Without its role the controller can't do anything in AWS, so it gets no
	// pods before the pod identity is ready.
	replicas := 0
	if in.observedPodIdentity.ready {
		replicas = 2
	}
	values := helmv1beta1.ReleaseSpecForProviderValues{
		"serviceAccount": map[string]any{"name": controllerServiceAccount},
		"replicaCount":   replicas,
	}
	if in.observedPodIdentity.clusterName != "" {
		values["clusterName"] = in.observedPodIdentity.clusterName
	}
	// Without the VPC's ID the controller asks the EC2 metadata service for it.
	if vpcID := ptr.Deref(in.vpcID, ""); vpcID != "" {
		values["vpcId"] = vpcID
	}

	managementPolicies := policies[helmv1beta1.ReleaseSpecManagementPoliciesItem](in.parameters)
	if len(ptr.Deref(managementPolicies, nil)) == 0 {
		managementPolicies = &[]helmv1beta1.ReleaseSpecManagementPoliciesItem{"*"}
	}
	var providerConfigRef *helmv1beta1.ReleaseSpecProviderConfigRef
	if name := ptr.Deref(in.helm.ProviderConfigName, ""); name != "" {
		providerConfigRef = &helmv1beta1.ReleaseSpecProviderConfigRef{Kind: ptr.To("ProviderConfig"), Name: ptr.To(name)}
	}

	resources, err := toComposedResources(map[resource.Name]any{
		keyRelease: &helmv1beta1.Release{
			APIVersion: ptr.To(helmv1beta1.ReleaseAPIVersionhelmMCrossplaneIoV1Beta1),
			Kind:       ptr.To(helmv1beta1.ReleaseKindRelease),
			// The external name is the name of the Helm release in the cluster.
			// Another one would install a second controller next to one that runs,
			// and Helm takes no more than 53 characters, which a generated name can
			// exceed.
			Metadata: &metav1.ObjectMeta{Annotations: &map[string]string{"crossplane.io/external-name": "helmrelease"}},
			Spec: &helmv1beta1.ReleaseSpec{
				ManagementPolicies: managementPolicies,
				ProviderConfigRef:  providerConfigRef,
				RollbackLimit:      ptr.To[int32](3),
				ForProvider: &helmv1beta1.ReleaseSpecForProvider{
					Chart: &helmv1beta1.ReleaseSpecForProviderChart{
						Name:       in.helm.Chart.Name,
						Repository: in.helm.Chart.Repo,
						Version:    in.helm.Chart.Version,
					},
					Namespace: ptr.To(controllerNamespace),
					Values:    &values,
				},
			},
		},
	})
	return built{resources: resources}, err
}
