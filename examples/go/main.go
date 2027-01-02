// A web server with user data, a custom image, Managed Valkey, Pantech Tunnel
// and an HTTPS load balancer with a web application firewall.
package main

import (
	"os"

	"github.com/Pantech-Dynamics/pulumi-pantech/sdk/go/pantech"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi/config"
)

func main() {
	pulumi.Run(program)
}

func program(ctx *pulumi.Context) error {
	cfg := config.New(ctx, "")
	userData, err := os.ReadFile("cloud-init.yaml")
	if err != nil {
		return err
	}

	// 1. A web server configured on first boot with user data.

	// The SSH key you log in with. Images have no password login.
	admin, err := pantech.NewSshKey(ctx, "admin", &pantech.SshKeyArgs{
		Name:      pulumi.String("admin"),
		PublicKey: pulumi.String(cfg.Require("sshPublicKey")),
	})
	if err != nil {
		return err
	}

	// UserData runs once, on the first boot. Pulumi stores it as an encrypted
	// secret; fetch real secrets at boot instead of writing them here.
	web, err := pantech.NewInstance(ctx, "web", &pantech.InstanceArgs{
		Name:      pulumi.String("web-1"),
		PlanSlug:  pulumi.String("individual"),
		ImageSlug: pulumi.String("ubuntu-24-04"),
		Region:    pulumi.String("af-abj"),
		SshKeyId:  admin.ID(),
		UserData:  pulumi.String(string(userData)),
	})
	if err != nil {
		return err
	}

	// 2. A custom image of a configured server. An image is made from a
	// stopped instance.
	builder, err := pantech.NewInstance(ctx, "builder", &pantech.InstanceArgs{
		Name:         pulumi.String("image-builder"),
		PlanSlug:     pulumi.String("individual"),
		ImageSlug:    pulumi.String("ubuntu-24-04"),
		Region:       pulumi.String("af-abj"),
		SshKeyId:     admin.ID(),
		UserData:     pulumi.String(string(userData)),
		DesiredState: pulumi.String("stopped"),
	})
	if err != nil {
		return err
	}
	golden, err := pantech.NewImage(ctx, "golden", &pantech.ImageArgs{
		Name:             pulumi.String("web-golden"),
		Description:      pulumi.String("Ubuntu 24.04 + nginx"),
		SourceInstanceId: builder.ID(),
		Timeouts:         &pantech.ImageTimeoutsArgs{Create: pulumi.String("60m")},
	})
	if err != nil {
		return err
	}
	// A custom image launches only in the region it was made in.
	fromImage, err := pantech.NewInstance(ctx, "from-image", &pantech.InstanceArgs{
		Name:     pulumi.String("web-2"),
		PlanSlug: pulumi.String("individual"),
		ImageId:  golden.ID(),
		Region:   pulumi.String("af-abj"),
		SshKeyId: admin.ID(),
	})
	if err != nil {
		return err
	}

	// 3. Managed Valkey, a Redis-protocol cache, in a private network.
	network, err := pantech.NewNetwork(ctx, "main", &pantech.NetworkArgs{
		Name: pulumi.String("main"),
		Cidr: pulumi.String("10.0.0.0/16"),
	})
	if err != nil {
		return err
	}
	data, err := pantech.NewSubnet(ctx, "data", &pantech.SubnetArgs{
		NetworkId: network.ID(),
		Name:      pulumi.String("data"),
		Cidr:      pulumi.String("10.0.2.0/24"),
	})
	if err != nil {
		return err
	}
	cache, err := pantech.NewDatabase(ctx, "cache", &pantech.DatabaseArgs{
		Name:        pulumi.String("sessions"),
		Engine:      pulumi.String("valkey"),
		Version:     pulumi.String("8"),
		PlanSlug:    pulumi.String("starter"),
		ZoneId:      pulumi.String("af-abj-2"),
		SubnetId:    data.ID(),
		AccessRules: pulumi.StringArray{pulumi.String("10.0.0.0/16")},
		// "allkeys-lru" for a cache; keep the default "noeviction" for job queues.
		EvictionPolicy: pulumi.String("allkeys-lru"),
		// Set with: pulumi config set --secret valkeyPassword <16+ characters>
		PasswordWo: cfg.RequireSecret("valkeyPassword"),
		// Increase this whenever you change the password.
		PasswordWoVersion: pulumi.Int(1),
	})
	if err != nil {
		return err
	}

	// 4. Pantech Tunnel: publish a service on a private machine.
	tunnel, err := pantech.NewTunnel(ctx, "app", &pantech.TunnelArgs{
		Name:        pulumi.String("my-app"),
		Description: pulumi.String("Staff dashboard"),
	})
	if err != nil {
		return err
	}
	// A one-time login code instead of a long-lived secret.
	laptop, err := pantech.NewTunnelCredential(ctx, "laptop", &pantech.TunnelCredentialArgs{
		Name:       pulumi.String("dev-laptop"),
		Enrollment: pulumi.Bool(true),
	})
	if err != nil {
		return err
	}

	// 5. An HTTPS load balancer behind Cloudflare, with the WAF.
	certificate, err := pantech.NewCertificate(ctx, "shop", &pantech.CertificateArgs{
		Names: pulumi.StringArray{pulumi.String("shop.example.com")},
	})
	if err != nil {
		return err
	}
	shop, err := pantech.NewLoadBalancer(ctx, "shop", &pantech.LoadBalancerArgs{
		Name:          pulumi.String("shop"),
		ZoneId:        pulumi.String("af-abj-1"),
		Protocol:      pulumi.String("https"),
		PublicPort:    pulumi.Int(443),
		CertificateId: certificate.ID(),
		RedirectHttp:  pulumi.Bool(true),
		InstanceIds:   pulumi.StringArray{web.ID(), fromImage.ID()},
		// The WAF must be enabled when the load balancer is created.
		Waf: &pantech.LoadBalancerWafArgs{
			Mode:     pulumi.String("detect"),
			Paranoia: pulumi.Int(1),
		},
		// Real visitor address from Cloudflare's header; only Cloudflare may connect.
		TrustedProxies: &pantech.LoadBalancerTrustedProxiesArgs{Preset: pulumi.String("cloudflare")},
		CidrPresets:    pulumi.StringArray{pulumi.String("cloudflare")},
		RateLimits: pantech.LoadBalancerRateLimitArray{
			&pantech.LoadBalancerRateLimitArgs{
				PathPrefix:    pulumi.String("/login"),
				Requests:      pulumi.Int(10),
				WindowSeconds: pulumi.Int(60),
			},
		},
	})
	if err != nil {
		return err
	}

	// 6. Monitoring and alerts (Pantech Pro): hear about many servers created.
	// Needs Pantech Pro; remove it if your organization does not have it. Each
	// type is one rule per organization. Parameters left out keep their defaults.
	serverBurst, err := pantech.NewAlertRule(ctx, "servers", &pantech.AlertRuleArgs{
		Type:       pulumi.String("vm_burst"),
		Parameters: pulumi.IntMap{"count": pulumi.Int(10)},
		Channels: &pantech.AlertRuleChannelsArgs{
			Email:   pulumi.Bool(true),
			Inbox:   pulumi.Bool(true),
			Webhook: pulumi.Bool(true),
		},
		CooldownMinutes: pulumi.Int(120),
	})
	if err != nil {
		return err
	}

	ctx.Export("webIp", web.PublicIpv4)
	ctx.Export("imageId", golden.ID())
	ctx.Export("cacheUri", cache.ConnectionUri)
	ctx.Export("tunnelUrl", tunnel.Url)
	ctx.Export("tunnelRunCommand", tunnel.RunCommand)
	ctx.Export("tunnelLoginCode", laptop.EnrollmentCode) // a secret
	ctx.Export("shopAddress", shop.PublicIpAddress)
	ctx.Export("serverBurstRule", serverBurst.EffectiveParameters)
	return nil
}
