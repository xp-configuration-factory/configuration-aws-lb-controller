# configuration-aws-lb-controller

This repository provides a Crossplane configuration to install the AWS Load Balancer Controller in an EKS cluster, using EKS Pod Identity for secure access to AWS without static credentials.

## Overview

This configuration creates a complete AWS Load Balancer Controller deployment with the following components:

- **AWSLBController**: The main composite resource that orchestrates the deployment of the AWS Load Balancer Controller
- **PodIdentity**: Creates an IAM role and an EKS Pod Identity association that give the controller its AWS API access
- **Helm Release**: Deploys the AWS Load Balancer Controller Helm chart with proper configuration
- **Usage**: Ensures proper deletion ordering between the controller and the EKS cluster

The AWS Load Balancer Controller enables you to:
- Provision Application Load Balancers (ALB) for Kubernetes Ingress resources
- Provision Network Load Balancers (NLB) for Kubernetes Service resources of type LoadBalancer
- Support advanced ALB features like SSL termination, routing rules, and AWS WAF integration
- Automatically manage target registration and health checks

## Architecture

### Resource Dependencies

```
AWSLBController
├── PodIdentity (IAM Role + Pod Identity Association)
│   ├── IAM Role (with AWS Load Balancer Controller policy)
│   └── PodIdentityAssociation (links service account to IAM role)
├── Helm Release (AWS Load Balancer Controller chart)
│   └── Depends on: cluster name from PodIdentity status
└── Usage (ensures proper deletion ordering with EKS)
```

### Key Features

- **Security**: Uses EKS Pod Identity instead of static AWS credentials: an IAM role that `pods.eks.amazonaws.com` may assume, associated with the controller's service account
- **Dependency Management**: The Helm release takes the EKS cluster name from the `PodIdentity`, and starts the controller's pods once the `PodIdentity` is ready
- **Official Policy**: Uses the exact IAM policy from AWS Load Balancer Controller v2.8.3 repository
- **Proper Cleanup**: A `Usage` ensures the controller is deleted before the EKS cluster

## Deployment

### Prerequisites

- An EKS cluster created by an `EKS` resource of [configuration-aws-eks](https://github.com/upbound/configuration-aws-eks), in the same namespace as the `AWSLBController`. It also installs the `eks-pod-identity-agent` add-on, without which EKS Pod Identity doesn't work.
- The label `platform.upbound.io/deletion-ordering: enabled` on that `EKS` resource. The `Usage` finds the cluster to protect by this label only: without a labelled `EKS` in the namespace the `AWSLBController` doesn't become ready, and with several the `Usage` may protect another cluster.
- A `ProviderConfig` of the AWS provider (`aws.m.upbound.io/v1beta1`) in the same namespace, named `default` unless you set `providerConfigName`

### Basic Deployment

1. **Create the AWSLBController resource:**

```yaml
apiVersion: aws.platform.upbound.io/v1alpha1
kind: AWSLBController
metadata:
  name: my-lb-controller
  namespace: default
spec:
  parameters:
    region: us-west-2
    clusterNameSelector:
      matchLabels:
        crossplane.io/composite: my-eks-cluster  # name of the EKS resource
    helm:
      providerConfigName: my-helm-provider-config
```

2. **The controller will automatically:**
   - Create an IAM role with the required permissions
   - Set up pod identity association for the service account
   - Deploy the AWS Load Balancer Controller once the cluster name is known
   - Configure proper cleanup ordering
   - Report the name of the EKS cluster in `status.clusterName` and the ARN of the IAM role in `status.roleArn`

### Advanced Configuration

You can customize the deployment with additional parameters:

```yaml
apiVersion: aws.platform.upbound.io/v1alpha1
kind: AWSLBController
metadata:
  name: my-lb-controller
  namespace: default
spec:
  parameters:
    region: us-west-2
    # Specify the name of the cluster in AWS directly. Alternatives:
    # clusterNameSelector, as above, or clusterNameRef with the name of the
    # Cluster managed resource (eks.aws.m.upbound.io)
    clusterName: my-specific-cluster

    # Customize Helm chart
    helm:
      providerConfigName: my-helm-config
      chart:
        version: "1.8.3"  # Specific chart version

    # Control resource cleanup. To keep the role, the association and the
    # Helm release when the AWSLBController is deleted, leave out Delete:
    # ["Create", "Observe", "Update", "LateInitialize"]
    managementPolicies: ["*"]

    # Specify AWS provider config
    providerConfigName: my-aws-provider-config
```

`chart` may set only a `version`: `name` and `repo` keep their defaults. A `chart` without a `version` installs the newest one. The IAM policy is the one of controller v2.8.3 whatever the chart version, so a newer controller may need more permissions.

### Integration with EKS Configuration

This configuration is designed to work seamlessly with the Upbound EKS configuration:

```yaml
# Deploy the network and the EKS cluster first
apiVersion: aws.platform.upbound.io/v1alpha1
kind: Network
metadata:
  name: my-cluster
  namespace: default
spec:
  parameters:
    id: my-cluster  # the EKS with the same id uses this network
    region: us-west-2

---
apiVersion: aws.platform.upbound.io/v1alpha1
kind: EKS
metadata:
  name: my-cluster
  namespace: default
  labels:
    platform.upbound.io/deletion-ordering: enabled  # the Usage finds the EKS by this label
spec:
  parameters:
    id: my-cluster
    region: us-west-2
    nodes:
      count: 2
    # ... other EKS parameters

---
# Then deploy Load Balancer Controller
apiVersion: aws.platform.upbound.io/v1alpha1
kind: AWSLBController
metadata:
  name: my-lb-controller
  namespace: default
spec:
  parameters:
    region: us-west-2
    clusterNameSelector:
      matchLabels:
        crossplane.io/composite: my-cluster
    helm:
      providerConfigName: my-cluster  # created by the EKS, named after its id
```

## Testing

### Composition Tests

Run composition tests to validate the resource generation:

```bash
up test run tests/test-awslbcontroller
```

These tests verify:
- PodIdentity resource is created with correct IAM policy, for each way to name the cluster
- Helm Release resource is created with proper configuration, before and after the PodIdentity is ready
- Usage resource is created for deletion ordering
- The status reports the cluster name and the role ARN

### End-to-End Tests

Run full end-to-end tests with real AWS resources:

```bash
up test run tests/e2etest-awslbcontroller --e2e
```

The test reads no AWS credentials from your environment. Its `ProviderConfig` authenticates by Upbound web identity with the IAM role named in `tests/e2etest-awslbcontroller/main.go`. To run it in your own AWS account, replace the role ARN with a role that trusts Upbound's identity provider.

The E2E test creates:
- Network (VPC, subnets, security groups)
- EKS (EKS cluster with a node group)
- AWSLBController (Load Balancer Controller)

### Manual Verification

After deployment, verify the controller is working. Run these commands against the EKS cluster, not the control plane:

```bash
# Check controller pods
kubectl get pods -n kube-system -l app.kubernetes.io/name=aws-load-balancer-controller

# Check controller logs
kubectl logs -n kube-system deployment/helmrelease-aws-load-balancer-controller

# Test ALB creation with an Ingress, for a Service my-service that exists
kubectl apply -f - <<EOF
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: test-alb
  annotations:
    kubernetes.io/ingress.class: alb
    alb.ingress.kubernetes.io/scheme: internet-facing
    alb.ingress.kubernetes.io/target-type: ip
spec:
  rules:
  - http:
      paths:
      - path: /
        pathType: Prefix
        backend:
          service:
            name: my-service
            port:
              number: 80
EOF
```

## Troubleshooting

### Common Issues

1. **"Chart cannot be installed without a valid clusterName!"**
   - The Helm release reports this until the PodIdentity provides the actual cluster name, and is then retried
   - If it persists, check that your EKS cluster is ready and that `clusterName`, `clusterNameRef` or `clusterNameSelector` names it

2. **IAM permission errors**
   - The configuration uses the official AWS Load Balancer Controller IAM policy
   - Ensure your AWS provider has sufficient permissions to create IAM roles and EKS Pod Identity associations

3. **Helm provider configuration missing**
   - If using EKS, the Helm provider config is created automatically, named after the `id` of the EKS
   - For custom setups, ensure a `ProviderConfig` (`helm.m.crossplane.io/v1beta1`) exists in the namespace of the `AWSLBController`

4. **The AWSLBController doesn't become ready although the controller runs**
   - Check that the `EKS` in its namespace has the label `platform.upbound.io/deletion-ordering: enabled`

### Debugging

Find the composed resources by the label `crossplane.io/composite`: Crossplane generates their names, starting with the name of the `AWSLBController`, when it creates them. On the control plane:

```bash
# Check AWSLBController status
kubectl describe awslbcontroller my-lb-controller -n default

# Check PodIdentity status
kubectl describe podidentity -n default -l crossplane.io/composite=my-lb-controller

# Check Helm Release status
kubectl describe releases.helm.m.crossplane.io -n default -l crossplane.io/composite=my-lb-controller

# Check Usage status
kubectl describe usages.protection.crossplane.io -n default -l crossplane.io/composite=my-lb-controller
```

On the EKS cluster:

```bash
# Check controller deployment
kubectl describe deployment helmrelease-aws-load-balancer-controller -n kube-system
```

## Dependencies

This configuration depends on:

- **configuration-aws-eks-pod-identity** (`>=v2.0.0`): Provides PodIdentity, and installs configuration-aws-eks and configuration-aws-network
- **provider-helm**: Deploys the AWS Load Balancer Controller Helm chart
- **function-auto-ready**: Marks composed resources ready when their `Ready` condition is true

## Version Information

- **Helm Chart**: aws-load-balancer-controller 1.8.3 by default
- **Application**: AWS Load Balancer Controller v2.8.3
- **IAM Policy**: From kubernetes-sigs/aws-load-balancer-controller v2.8.3

## Next Steps

Consider these enhancements for production use:

1. **Monitoring Integration**: Add ServiceMonitor resources for Prometheus monitoring
2. **Custom Webhook Configuration**: Configure admission webhooks for advanced validation
3. **Multi-Region Support**: Extend for multi-region EKS deployments
4. **Resource Tagging**: Add comprehensive tagging for cost management and governance
5. **Network Policy Integration**: Configure network policies for additional security

## Contributing

This configuration follows the Upbound DevEx patterns. For contributions:

1. Test changes with `up test run tests/*`
2. Ensure examples are updated to match any API changes
3. Update documentation for new parameters or features
4. Follow RFC 1123 naming conventions for all resources

For more information about Crossplane and Upbound configurations, visit:
- [Crossplane Documentation](https://docs.crossplane.io/)
- [Upbound Documentation](https://docs.upbound.io/)
- [AWS Load Balancer Controller Documentation](https://kubernetes-sigs.github.io/aws-load-balancer-controller/)
