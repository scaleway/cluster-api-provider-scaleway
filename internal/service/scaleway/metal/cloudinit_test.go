package metal

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"io"
	"math/rand/v2"
	"strings"
	"testing"

	. "github.com/onsi/gomega"

	"github.com/scaleway/scaleway-sdk-go/scw"
	"gopkg.in/yaml.v3"

	infrav1 "github.com/scaleway/cluster-api-provider-scaleway/api/v1alpha2"
)

// fileContent returns the decoded content of a cloud-config write_files entry,
// decompressing gz+b64 contents.
func fileContent(entry any) (string, error) {
	file, _ := entry.(map[string]any)
	content, _ := file["content"].(string)

	if file["encoding"] != gzipBase64Encoding {
		return content, nil
	}

	compressed, err := base64.StdEncoding.DecodeString(content)
	if err != nil {
		return "", err
	}

	r, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return "", err
	}

	decoded, err := io.ReadAll(r)

	return string(decoded), err
}

// decodedUserData returns the user data followed by the decoded contents of
// its write_files entries, so that tests can look for substrings of
// compressed files.
func decodedUserData(userData []byte) (string, error) {
	parsed := map[string]any{}
	if err := yaml.Unmarshal(userData, &parsed); err != nil {
		return "", err
	}

	decoded := string(userData)

	writeFiles, _ := parsed["write_files"].([]any)
	for _, entry := range writeFiles {
		content, err := fileContent(entry)
		if err != nil {
			return "", err
		}

		decoded += "\n" + content
	}

	return decoded, nil
}

// defaultedProvisioning returns the provisioning of an Elastic Metal machine
// with no overrides, as defaulted by the API server (see the
// +kubebuilder:default markers of ElasticMetalProvisioning).
var defaultedProvisioning = infrav1.ElasticMetalProvisioning{
	ImageBuilderURLFormat:      "https://github.com/kubernetes-sigs/image-builder/archive/refs/tags/%s.tar.gz",
	ImageBuilderTag:            "v0.1.55",
	ContainerdServiceURLFormat: "https://raw.githubusercontent.com/containerd/containerd/v%s/containerd.service",
	ContainerdVersion:          "2.3.2",
	RuncVersion:                "1.4.3",
	CrictlVersion:              "1.36.0",
	RebootOnKernelUpgrade:      new(true),
}

func TestProvisioningCloudConfig(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name              string
		osName            string
		kubernetesVersion string
		provisioning      infrav1.ElasticMetalProvisioning
		vlanID            *uint32
		wantErr           bool
		contains          []string
		notContains       []string
	}{
		{
			// The defaults of the API server were not applied.
			name:              "empty provisioning",
			osName:            "Ubuntu",
			kubernetesVersion: "v1.31.2",
			provisioning:      infrav1.ElasticMetalProvisioning{},
			wantErr:           true,
		},
		{
			name:              "provisioning with an empty field",
			osName:            "Ubuntu",
			kubernetesVersion: "v1.31.2",
			provisioning: func() infrav1.ElasticMetalProvisioning {
				p := defaultedProvisioning
				p.CrictlVersion = ""

				return p
			}(),
			wantErr: true,
		},
		{
			name:              "Ubuntu with the defaults of the API server",
			osName:            "Ubuntu",
			kubernetesVersion: "v1.31.2",
			provisioning:      defaultedProvisioning,
			contains: []string{
				"#cloud-config",
				"write_files:",
				"- path: /var/lib/ansible/elastic-metal-node.yml",
				"ansible:",
				"install_method: distro",
				"setup_controller:",
				"playbook_name: elastic-metal-node.yml",
				// image-builder pinned to the default tag.
				"https://github.com/kubernetes-sigs/image-builder/archive/refs/tags/v0.1.55.tar.gz",
				"/var/lib/ansible/image-builder-0.1.55/images/capi/ansible/roles/node",
				"/var/lib/ansible/image-builder-0.1.55/images/capi/ansible/roles/containerd",
				"/var/lib/ansible/image-builder-0.1.55/images/capi/ansible/roles/kubernetes",
				// Kubernetes packages pinned to the Machine version.
				"kubernetes_semver: v1.31.2",
				"kubernetes_deb_repo: https://pkgs.k8s.io/core:/stable:/v1.31/deb/",
				"kubernetes_deb_gpg_key: https://pkgs.k8s.io/core:/stable:/v1.31/deb/Release.key",
				"kubernetes_deb_version: 1.31.2-*",
				// Component versions.
				"containerd_version: 2.3.2",
				"containerd_service_url: https://raw.githubusercontent.com/containerd/containerd/v2.3.2/containerd.service",
				"runc_version: 1.4.3",
				// Vars required by the image-builder role templates but not
				// defined in their defaults (normally passed by Packer).
				"pause_image: registry.k8s.io/pause:3.10.2",
				"containerd_additional_settings: \"\"",
				"crictl_version: 1.36.0",
				// Packer playbook-level variables.
				"systemd_prefix: /usr/lib/systemd",
				"sysusr_prefix: /usr",
				"sysusrlocal_prefix: /usr/local",
				"kubernetes_source_type: pkg",
				"kubernetes_container_registry: registry.k8s.io",
				"containerd_wasm_shims_runtimes: \"\"",
				// The roles must be run with include_role tasks after the
				// image-builder download, not with the play-level roles
				// keyword (roles are resolved before any task runs).
				"tasks:",
				"ansible.builtin.unarchive:",
				"ansible.builtin.include_role:",
				"packer_builder_type: \"\"",
				"packer_build_name: \"\"",
			},
			notContains: []string{
				// Image-build specific roles must not run on a live server.
				"roles/sysprep",
				"roles/providers",
				"roles/load_additional_components",
				"roles/ecr_credential_provider",
				// No Private Network by default.
				"51-private-network.yaml",
				"pn_iface",
				"kubelet_extra_args",
				"grep -q -- --node-ip=",
				// No extra playbook by default.
				"extra-playbook.yml",
			},
		},
		{
			name:              "Ubuntu with a private network",
			osName:            "Ubuntu",
			kubernetesVersion: "v1.31.2",
			provisioning:      defaultedProvisioning,
			vlanID:            scw.Uint32Ptr(42),
			contains: []string{
				// The playbook configures the VLAN interface, tagged on the
				// interface of the IPv4 default route, with netplan.
				"pn_vlan_id: 42",
				`pn_iface: "{{ ansible_facts['default_ipv4']['interface'] }}.{{ pn_vlan_id }}"`,
				"ansible.builtin.assert:",
				"dest: /etc/netplan/51-private-network.yaml",
				`mode: "0600"`,
				"'id': pn_vlan_id,",
				"'dhcp4': true",
				"'optional': true",
				// The Instance metadata service routes pushed by the Private
				// Network (DHCP and IPv6 router advertisements) are overridden, so that cloud-init falls
				// back to the Elastic Metal URL after a reboot.
				"'routes': [{'to': '169.254.42.42/32', 'type': 'unreachable', 'metric': 1}, {'to': 'fd00:42::42/128', 'type': 'unreachable', 'metric': 1}]",
				"ansible.builtin.command: netplan apply",
				"when: pn_netplan.changed",
				// It waits for the DHCP-assigned private IPv4, and makes
				// kubelet advertise it as node IP.
				"ansible.builtin.command: ip -4 -o addr show dev {{ pn_iface }}",
				"retries: 120",
				`kubelet_extra_args: "--node-ip={{ pn_addr.stdout | regex_search('(?<=inet )[0-9.]+') }}"`,
				// The bootstrap commands do not run when the Private Network
				// tasks failed.
				"runcmd:",
				"- grep -q -- --node-ip= /etc/default/kubelet || exit 1",
			},
			notContains: []string{
				// The Private Network is configured by the playbook only.
				"configure-private-network.sh",
			},
		},
		{
			name:              "Ubuntu lowercase with overrides",
			osName:            "ubuntu",
			kubernetesVersion: "v1.32.0",
			provisioning: infrav1.ElasticMetalProvisioning{
				ImageBuilderURLFormat:      "https://mirror.example.com/kubernetes-sigs/image-builder/%s.tar.gz",
				ImageBuilderTag:            "v0.1.54",
				ContainerdServiceURLFormat: "https://mirror.example.com/containerd/v%s/containerd.service",
				ContainerdVersion:          "2.2.0",
				RuncVersion:                "1.3.0",
				CrictlVersion:              "1.35.0",
				RebootOnKernelUpgrade:      new(true),
			},
			contains: []string{
				"https://mirror.example.com/kubernetes-sigs/image-builder/v0.1.54.tar.gz",
				"/var/lib/ansible/image-builder-0.1.54/images/capi/ansible/roles/node",
				"kubernetes_deb_version: 1.32.0-*",
				"containerd_version: 2.2.0",
				"containerd_service_url: https://mirror.example.com/containerd/v2.2.0/containerd.service",
				"runc_version: 1.3.0",
				"crictl_version: 1.35.0",
			},
			notContains: []string{
				"github.com/kubernetes-sigs/image-builder",
				"raw.githubusercontent.com/containerd",
				"containerd_version: 2.3.2",
			},
		},
		{
			name:              "Ubuntu with an extra playbook",
			osName:            "Ubuntu",
			kubernetesVersion: "v1.31.2",
			provisioning: func() infrav1.ElasticMetalProvisioning {
				p := defaultedProvisioning
				p.ExtraPlaybookURL = "https://example.com/my-node-setup.yml"

				return p
			}(),
			contains: []string{
				// The extra playbook is downloaded and run after the
				// image-builder roles.
				"- name: Download the extra playbook",
				"url: https://example.com/my-node-setup.yml",
				"dest: /var/lib/ansible/extra-playbook.yml",
				"- name: Run the extra playbook",
				"cmd: ansible-playbook /var/lib/ansible/extra-playbook.yml",
				"roles/kubernetes",
			},
		},
		{
			// rebootOnKernelUpgrade defaults to true, also when the defaults
			// of the API server were not applied (nil).
			name:              "Ubuntu reboots on an upgraded kernel by default",
			osName:            "Ubuntu",
			kubernetesVersion: "v1.31.2",
			provisioning:      defaultedProvisioning,
			contains: []string{
				"- name: Reboot on the upgraded kernel before the node joins the cluster",
				"latest=$(linux-version list | linux-version sort | tail -n 1)",
				"touch /var/lib/ansible/rebooted",
				"systemctl reboot",
				// The task blocks until the reboot stops it, so that the
				// bootstrap data never starts on the old kernel.
				"sleep 900",
				// After the reboot, the files written in /run by write_files
				// (e.g. the kubeadm configuration) are restored before the
				// bootstrap commands run.
				"runcmd:",
				"- '[ ! -e /var/lib/ansible/rebooted ] || cloud-init single -n write_files --frequency always || exit 1'",
			},
		},
		{
			name:              "Ubuntu explicitly rebooting on an upgraded kernel",
			osName:            "Ubuntu",
			kubernetesVersion: "v1.31.2",
			provisioning: func() infrav1.ElasticMetalProvisioning {
				p := defaultedProvisioning
				p.RebootOnKernelUpgrade = new(true)

				return p
			}(),
			contains: []string{
				"- name: Reboot on the upgraded kernel before the node joins the cluster",
			},
		},
		{
			name:              "Ubuntu not rebooting on an upgraded kernel",
			osName:            "Ubuntu",
			kubernetesVersion: "v1.31.2",
			provisioning: func() infrav1.ElasticMetalProvisioning {
				p := defaultedProvisioning
				p.RebootOnKernelUpgrade = new(false)

				return p
			}(),
			notContains: []string{
				"Reboot on the upgraded kernel",
				"systemctl reboot",
				"cloud-init single",
				"runcmd:",
			},
		},
		{
			name:              "Ubuntu with a private network without VLAN ID",
			osName:            "Ubuntu",
			kubernetesVersion: "v1.31.2",
			provisioning:      defaultedProvisioning,
			vlanID:            scw.Uint32Ptr(0),
			wantErr:           true,
		},
		{
			name:    "Debian is not supported",
			osName:  "Debian",
			wantErr: true,
		},
		{
			name:    "unsupported OS",
			osName:  "Windows",
			wantErr: true,
		},
		{
			name:              "missing Kubernetes version",
			osName:            "Ubuntu",
			kubernetesVersion: "",
			wantErr:           true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			g := NewWithT(t)

			config, err := provisioningCloudConfig(tt.osName, tt.kubernetesVersion, tt.provisioning, tt.vlanID)
			if tt.wantErr {
				g.Expect(err).To(HaveOccurred())
				return
			}

			g.Expect(err).ToNot(HaveOccurred())
			for _, s := range tt.contains {
				g.Expect(config).To(ContainSubstring(s))
			}
			for _, s := range tt.notContains {
				g.Expect(config).ToNot(ContainSubstring(s))
			}

			// The cloud-config and the playbook it writes must be valid YAML.
			parsed, err := parseCloudConfig("provisioning cloud-config", config)
			g.Expect(err).ToNot(HaveOccurred())
			writeFiles, ok := parsed["write_files"].([]any)
			g.Expect(ok).To(BeTrue())
			playbook, ok := writeFiles[0].(map[string]any)["content"].(string)
			g.Expect(ok).To(BeTrue())
			var plays []map[string]any
			g.Expect(yaml.Unmarshal([]byte(playbook), &plays)).To(Succeed())
			g.Expect(plays).To(HaveLen(1))
			g.Expect(plays[0]).To(HaveKeyWithValue("hosts", "localhost"))
		})
	}
}

func TestComposeUserData(t *testing.T) {
	t.Parallel()

	const (
		serverID   = "11111111-1111-1111-1111-111111111111"
		serverName = "capi-cluster-md-0-abcdef-gfhij"
	)

	// Render a realistic provisioning cloud-config, to also validate its
	// preservation through the merge.
	provisioning, err := provisioningCloudConfig("Ubuntu", "v1.31.2", defaultedProvisioning, nil)
	if err != nil {
		t.Fatal(err)
	}

	// CABPK-style bootstrap data: a Jinja-templated cloud-config with
	// datasource references.
	jinjaBootstrap := []byte(`## template: jinja
#cloud-config
write_files:
- path: /run/kubeadm/kubeadm-join-config.yaml
  content: |
    name: '{{ ds.meta_data.hostname }}'
    provider-id: scaleway://baremetal/{{ ds.meta_data.zone }}/{{ ds.meta_data.id }}
runcmd:
- kubeadm join --config /run/kubeadm/kubeadm-join-config.yaml
users:
- name: ubuntu
  lock_passwd: true
`)

	t.Run("jinja cloud-config bootstrap data", func(t *testing.T) {
		t.Parallel()
		g := NewWithT(t)

		userData, err := composeUserData(provisioning, jinjaBootstrap, scw.ZoneNlAms2, serverID, serverName)
		g.Expect(err).ToNot(HaveOccurred())
		g.Expect(len(userData)).To(BeNumerically("<=", maxUserDataSize))

		content, err := decodedUserData(userData)
		g.Expect(err).ToNot(HaveOccurred())

		// The user data must be a single cloud-config document.
		g.Expect(content).To(HavePrefix("#cloud-config\n"))
		g.Expect(content).ToNot(ContainSubstring("## template: jinja"))
		g.Expect(content).ToNot(ContainSubstring("Content-Type:"))

		// Datasource references are rendered to the server values.
		g.Expect(content).To(ContainSubstring("scaleway://baremetal/nl-ams-2/" + serverID))
		g.Expect(content).To(ContainSubstring("name: '" + serverName + "'"))
		g.Expect(content).ToNot(ContainSubstring("ds.meta_data"))

		// The provisioning and bootstrap parts are both present.
		g.Expect(content).To(ContainSubstring("ansible:"))
		g.Expect(content).To(ContainSubstring("kubeadm join --config"))

		// The merged user data must be valid YAML, containing the playbook
		// (with its Jinja expressions, run by Ansible) and the bootstrap
		// files.
		parsed := map[string]any{}
		g.Expect(yaml.Unmarshal(userData, &parsed)).To(Succeed())
		writeFiles, ok := parsed["write_files"].([]any)
		g.Expect(ok).To(BeTrue())
		g.Expect(writeFiles).To(HaveLen(2))

		// The playbook compresses well: it is written gzip-compressed.
		g.Expect(writeFiles[0].(map[string]any)["encoding"]).To(Equal(gzipBase64Encoding))
		playbook, err := fileContent(writeFiles[0])
		g.Expect(err).ToNot(HaveOccurred())
		g.Expect(playbook).To(ContainSubstring("- name: Provision Kubernetes node"))
		g.Expect(playbook).To(ContainSubstring("ansible_facts['architecture']"))
		g.Expect(playbook).To(ContainSubstring("ansible.builtin.include_role:"))

		joinConfig, err := fileContent(writeFiles[1])
		g.Expect(err).ToNot(HaveOccurred())
		g.Expect(joinConfig).To(ContainSubstring("scaleway://baremetal/nl-ams-2/" + serverID))
	})

	t.Run("cloud-config bootstrap data without jinja header", func(t *testing.T) {
		t.Parallel()
		g := NewWithT(t)

		bootstrap := []byte("#cloud-config\nruncmd:\n- echo bootstrap\n")
		userData, err := composeUserData(provisioning, bootstrap, scw.ZoneFrPar1, serverID, serverName)
		g.Expect(err).ToNot(HaveOccurred())

		parsed := map[string]any{}
		g.Expect(yaml.Unmarshal(userData, &parsed)).To(Succeed())
		g.Expect(parsed["runcmd"]).To(Equal([]any{restoreWriteFilesCommand, "echo bootstrap"}))
	})

	t.Run("private network entries merge with the bootstrap data", func(t *testing.T) {
		t.Parallel()
		g := NewWithT(t)

		provisioningPN, err := provisioningCloudConfig("Ubuntu", "v1.31.2", defaultedProvisioning, scw.Uint32Ptr(42))
		g.Expect(err).ToNot(HaveOccurred())

		userData, err := composeUserData(provisioningPN, jinjaBootstrap, scw.ZoneNlAms2, serverID, serverName)
		g.Expect(err).ToNot(HaveOccurred())

		parsed := map[string]any{}
		g.Expect(yaml.Unmarshal(userData, &parsed)).To(Succeed())

		// The Private Network is configured by the playbook: no file is
		// written besides the playbook and the bootstrap file.
		writeFiles, ok := parsed["write_files"].([]any)
		g.Expect(ok).To(BeTrue())
		g.Expect(writeFiles).To(HaveLen(2))
		g.Expect(writeFiles[0].(map[string]any)["path"]).To(Equal("/var/lib/ansible/elastic-metal-node.yml"))

		// The Private Network tasks run before the kubernetes role, so that
		// it writes the node IP in /etc/default/kubelet.
		playbook, err := fileContent(writeFiles[0])
		g.Expect(err).ToNot(HaveOccurred())
		pnTasks := strings.Index(playbook, "dest: /etc/netplan/51-private-network.yaml")
		kubeletArgs := strings.Index(playbook, "kubelet_extra_args:")
		kubernetesRole := strings.Index(playbook, "roles/kubernetes")
		g.Expect(pnTasks).To(BeNumerically(">", 0))
		g.Expect(kubeletArgs).To(BeNumerically(">", pnTasks))
		g.Expect(kubernetesRole).To(BeNumerically(">", kubeletArgs))

		// The write_files restoration after a reboot and the Private Network
		// guard run before the node joins: the provisioning runcmd entries
		// come before the bootstrap ones.
		runcmd, ok := parsed["runcmd"].([]any)
		g.Expect(ok).To(BeTrue())
		g.Expect(runcmd).To(Equal([]any{
			"[ ! -e /var/lib/ansible/rebooted ] || cloud-init single -n write_files --frequency always || exit 1",
			"grep -q -- --node-ip= /etc/default/kubelet || exit 1",
			"kubeadm join --config /run/kubeadm/kubeadm-join-config.yaml",
		}))
	})

	t.Run("unrenderable datasource reference", func(t *testing.T) {
		t.Parallel()
		g := NewWithT(t)

		bootstrap := []byte("#cloud-config\nruncmd: ['echo {{ ds.meta_data.other }}']\n")
		_, err := composeUserData(provisioning, bootstrap, scw.ZoneFrPar1, serverID, serverName)
		g.Expect(err).To(HaveOccurred())
		g.Expect(err.Error()).To(ContainSubstring("ds.meta_data.other"))
	})

	t.Run("script bootstrap data", func(t *testing.T) {
		t.Parallel()
		g := NewWithT(t)

		_, err := composeUserData(provisioning, []byte("#!/bin/bash\necho bootstrap\n"), scw.ZoneFrPar1, serverID, serverName)
		g.Expect(err).To(HaveOccurred())
		g.Expect(err.Error()).To(ContainSubstring("cloud-config"))
	})

	t.Run("conflicting values", func(t *testing.T) {
		t.Parallel()
		g := NewWithT(t)

		provisioning := "#cloud-config\napt_update: false\n"
		bootstrap := []byte("#cloud-config\napt_update: true\n")
		_, err := composeUserData(provisioning, bootstrap, scw.ZoneFrPar1, serverID, serverName)
		g.Expect(err).To(HaveOccurred())
		g.Expect(err.Error()).To(ContainSubstring("apt_update"))
	})

	t.Run("equal non-composite values are merged", func(t *testing.T) {
		t.Parallel()
		g := NewWithT(t)

		provisioning := "#cloud-config\napt_update: false\n"
		bootstrap := []byte("#cloud-config\napt_update: false\nwrite_files: []\n")
		_, err := composeUserData(provisioning, bootstrap, scw.ZoneFrPar1, serverID, serverName)
		g.Expect(err).ToNot(HaveOccurred())
	})
}

// randomBytes returns n deterministic pseudo-random bytes, which do not
// compress.
func randomBytes(n int) []byte {
	r := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // test data
	b := make([]byte, n)

	for i := range b {
		b[i] = byte(r.Uint32())
	}

	return b
}

// provisioningUserDataBudget is the maximum size of the provisioning cloud-config with all options:
// control-plane bootstrap data takes about 13 KiB of the 16 KiB limit (maxUserDataSize).
const provisioningUserDataBudget = 2700

func TestProvisioningUserDataBudget(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)

	provisioning := defaultedProvisioning
	provisioning.RebootOnKernelUpgrade = new(true)
	provisioning.ExtraPlaybookURL = "https://example.com/my-node-setup.yml"

	config, err := provisioningCloudConfig("Ubuntu", "v1.36.1", provisioning, scw.Uint32Ptr(4094))
	g.Expect(err).ToNot(HaveOccurred())

	userData, err := composeUserData(config, []byte("#cloud-config\n"), scw.ZoneNlAms1,
		"11111111-1111-1111-1111-111111111111", "create-workload-cluster-abcdef-control-plane-abcde")
	g.Expect(err).ToNot(HaveOccurred())

	g.Expect(len(userData)).To(BeNumerically("<=", provisioningUserDataBudget),
		"the provisioning cloud-config takes %d bytes of the user data, over its budget of %d bytes: "+
			"it would not leave enough room for the bootstrap data of control-plane machines", len(userData), provisioningUserDataBudget)
}

func TestComposeUserDataSizeLimit(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)

	// Incompressible content (base64 of pseudo-random bytes, like PEM keys)
	// is kept as is, and makes the user data exceed the limit.
	random := randomBytes(maxUserDataSize)

	bootstrap := []byte("#cloud-config\nwrite_files:\n- path: /etc/big\n  content: " + base64.StdEncoding.EncodeToString(random) + "\n")

	_, err := composeUserData("#cloud-config\n", bootstrap, scw.ZoneFrPar1, "id", "name")
	g.Expect(err).To(HaveOccurred())
	g.Expect(err.Error()).To(ContainSubstring("exceeds the Elastic Metal user data limit of 16384 bytes"))
}

func TestCompressWriteFiles(t *testing.T) {
	t.Parallel()

	// pemLike is a key-like content that does not compress: it is kept as is.
	random := randomBytes(1200)

	pemLike := "-----BEGIN KEY-----\n" + base64.StdEncoding.EncodeToString(random) + "\n-----END KEY-----\n"
	compressible := strings.Repeat("- name: task\n  ansible.builtin.debug: {}\n", 50)

	newCloudConfig := func() map[string]any {
		return map[string]any{
			"write_files": []any{
				map[string]any{"path": "/compressible", "content": compressible},
				map[string]any{"path": "/key", "content": pemLike},
				map[string]any{"path": "/encoded", "content": "aGVsbG8gaGVsbG8gaGVsbG8gaGVsbG8gaGVsbG8K", "encoding": "b64"},
				map[string]any{"path": "/empty", "content": ""},
				map[string]any{"path": "/no-content"},
			},
		}
	}

	t.Run("compresses only the entries that get smaller", func(t *testing.T) {
		t.Parallel()
		g := NewWithT(t)

		cloudConfig := newCloudConfig()
		g.Expect(compressWriteFiles(cloudConfig)).To(Succeed())

		files := cloudConfig["write_files"].([]any)

		g.Expect(files[0].(map[string]any)["encoding"]).To(Equal(gzipBase64Encoding))
		g.Expect(len(files[0].(map[string]any)["content"].(string))).To(BeNumerically("<", len(compressible)))
		g.Expect(fileContent(files[0])).To(Equal(compressible))

		g.Expect(files[1]).To(Equal(map[string]any{"path": "/key", "content": pemLike}))
		g.Expect(files[2].(map[string]any)["encoding"]).To(Equal("b64"))
		g.Expect(files[2].(map[string]any)["content"]).To(Equal("aGVsbG8gaGVsbG8gaGVsbG8gaGVsbG8gaGVsbG8K"))
		g.Expect(files[3]).To(Equal(map[string]any{"path": "/empty", "content": ""}))
		g.Expect(files[4]).To(Equal(map[string]any{"path": "/no-content"}))
	})

	t.Run("is deterministic", func(t *testing.T) {
		t.Parallel()
		g := NewWithT(t)

		first, second := newCloudConfig(), newCloudConfig()
		g.Expect(compressWriteFiles(first)).To(Succeed())
		g.Expect(compressWriteFiles(second)).To(Succeed())
		g.Expect(first).To(Equal(second))
	})

	t.Run("no write_files", func(t *testing.T) {
		t.Parallel()
		g := NewWithT(t)

		g.Expect(compressWriteFiles(map[string]any{"runcmd": []any{"true"}})).To(Succeed())
	})
}

func TestIsSupportedOS(t *testing.T) {
	t.Parallel()

	g := NewWithT(t)

	g.Expect(isSupportedOS("Ubuntu")).To(BeTrue())
	g.Expect(isSupportedOS("ubuntu")).To(BeTrue())
	g.Expect(isSupportedOS("UBUNTU")).To(BeTrue())
	g.Expect(isSupportedOS("Debian")).To(BeFalse())
	g.Expect(isSupportedOS("debian")).To(BeFalse())
	g.Expect(isSupportedOS("Windows")).To(BeFalse())
	g.Expect(isSupportedOS("")).To(BeFalse())
}
