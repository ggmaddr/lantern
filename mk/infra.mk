# WS-B: Terraform (GKE, EKS) and the Helm chart. Owner: WS-B.
# Nothing here creates cloud resources unless APPROVED=yes is passed, and every
# infra-up-<cloud> has a matching infra-destroy-<cloud>.

INFRA_TF_DIR   := infra/terraform
INFRA_CHART    := deploy/helm/lantern
INFRA_CLOUDS   := gke eks
INFRA_NS       ?= lantern
EXPIRES_ON     ?= $(shell date -v+1d +%F 2>/dev/null || date -d tomorrow +%F)
KUBE_VERSION   ?=
KUBECONFORM_K8S ?= master

# infra-kernel-% and infra-helm-install-% are pattern rules, so they must stay out of .PHONY
# (make skips implicit rule search for phony targets).

export TF_VAR_expires_on := $(EXPIRES_ON)

.PHONY: infra-lint infra-fmt-check infra-validate infra-tflint infra-helm-lint infra-helm-template \
        infra-plan-gke infra-plan-eks infra-up-gke infra-up-eks infra-destroy-gke infra-destroy-eks infra-approved

infra-lint: infra-fmt-check infra-validate infra-tflint infra-helm-lint infra-helm-template ## Run every infra check (terraform fmt/validate, tflint, helm lint, helm template + kubeconform)

infra-fmt-check: ## terraform fmt -check on both modules
	terraform fmt -check -recursive $(INFRA_TF_DIR)

infra-validate: ## terraform init -backend=false and validate on both modules (downloads providers, creates nothing)
	@set -e; for c in $(INFRA_CLOUDS); do \
	  echo "== $$c"; \
	  terraform -chdir=$(INFRA_TF_DIR)/$$c init -backend=false -input=false >/dev/null; \
	  terraform -chdir=$(INFRA_TF_DIR)/$$c validate; \
	done

infra-tflint: ## tflint with the terraform recommended preset on both modules
	@set -e; for c in $(INFRA_CLOUDS); do \
	  echo "== $$c"; \
	  tflint --chdir=$(INFRA_TF_DIR)/$$c --init; \
	  tflint --chdir=$(INFRA_TF_DIR)/$$c; \
	done

infra-helm-lint: ## helm lint the chart
	helm lint $(INFRA_CHART)

infra-helm-template: ## Render the chart and check every object with kubeconform
	helm template lantern $(INFRA_CHART) -n $(INFRA_NS) \
	  | kubeconform -strict -summary -kubernetes-version $(KUBECONFORM_K8S) -

infra-approved:
	@test "$(APPROVED)" = "yes" || { \
	  echo "Refusing: pass APPROVED=yes only after Grady approved this apply in chat (region and node count stated)."; \
	  exit 1; }

infra-plan-gke: ## terraform plan for GKE (needs GCP_PROJECT; creates nothing)
	@test -n "$(GCP_PROJECT)" || { echo "Set GCP_PROJECT"; exit 1; }
	terraform -chdir=$(INFRA_TF_DIR)/gke init -input=false
	terraform -chdir=$(INFRA_TF_DIR)/gke plan -input=false -var project_id=$(GCP_PROJECT) -out=gke.tfplan

infra-plan-eks: ## terraform plan for EKS (needs KUBE_VERSION; creates nothing)
	@test -n "$(KUBE_VERSION)" || { echo "Set KUBE_VERSION (see aws eks describe-cluster-versions)"; exit 1; }
	terraform -chdir=$(INFRA_TF_DIR)/eks init -input=false
	terraform -chdir=$(INFRA_TF_DIR)/eks plan -input=false -var kubernetes_version=$(KUBE_VERSION) -out=eks.tfplan

infra-up-gke: infra-approved infra-plan-gke ## Apply the GKE plan (APPROVED=yes), write kubeconfig and node-kernel.txt
	terraform -chdir=$(INFRA_TF_DIR)/gke apply -input=false gke.tfplan
	terraform -chdir=$(INFRA_TF_DIR)/gke output -raw kubeconfig > $(INFRA_TF_DIR)/gke/kubeconfig
	$(MAKE) infra-kernel-gke

infra-up-eks: infra-approved infra-plan-eks ## Apply the EKS plan (APPROVED=yes), write kubeconfig and node-kernel.txt
	terraform -chdir=$(INFRA_TF_DIR)/eks apply -input=false eks.tfplan
	terraform -chdir=$(INFRA_TF_DIR)/eks output -raw kubeconfig > $(INFRA_TF_DIR)/eks/kubeconfig
	$(MAKE) infra-kernel-eks

infra-kernel-%: ## Record node name, OS image, kernel and kubelet version into infra/terraform/<cloud>/node-kernel.txt
	@{ echo "# $* nodes, read $$(date -u +%FT%TZ)"; \
	  KUBECONFIG=$(INFRA_TF_DIR)/$*/kubeconfig kubectl get nodes \
	    -o custom-columns=NODE:.metadata.name,OS_IMAGE:.status.nodeInfo.osImage,KERNEL:.status.nodeInfo.kernelVersion,KUBELET:.status.nodeInfo.kubeletVersion,ARCH:.status.nodeInfo.architecture,RUNTIME:.status.nodeInfo.containerRuntimeVersion; \
	} > $(INFRA_TF_DIR)/$*/node-kernel.txt
	@cat $(INFRA_TF_DIR)/$*/node-kernel.txt

infra-helm-install-%: ## helm install the chart into the <cloud> cluster (stub images unless overridden)
	KUBECONFIG=$(INFRA_TF_DIR)/$*/kubeconfig helm upgrade --install lantern $(INFRA_CHART) \
	  -n $(INFRA_NS) --create-namespace $(HELM_ARGS)

infra-destroy-gke: ## Destroy everything the GKE module created
	@test -n "$(GCP_PROJECT)" || { echo "Set GCP_PROJECT"; exit 1; }
	terraform -chdir=$(INFRA_TF_DIR)/gke destroy -input=false -auto-approve -var project_id=$(GCP_PROJECT)
	rm -f $(INFRA_TF_DIR)/gke/kubeconfig $(INFRA_TF_DIR)/gke/gke.tfplan

infra-destroy-eks: ## Destroy everything the EKS module created
	@test -n "$(KUBE_VERSION)" || { echo "Set KUBE_VERSION (same value as at apply)"; exit 1; }
	terraform -chdir=$(INFRA_TF_DIR)/eks destroy -input=false -auto-approve -var kubernetes_version=$(KUBE_VERSION)
	rm -f $(INFRA_TF_DIR)/eks/kubeconfig $(INFRA_TF_DIR)/eks/eks.tfplan
