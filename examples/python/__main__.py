"""A web server with user data, a custom image, Managed Valkey, Pantech Tunnel
and an HTTPS load balancer with a web application firewall."""

from pathlib import Path

import pulumi
import pulumi_pantech as pantech

config = pulumi.Config()
user_data = (Path(__file__).parent / "cloud-init.yaml").read_text()

# 1. A web server configured on first boot with user data. ------------------

# The SSH key you log in with. Images have no password login.
admin = pantech.SshKey("admin", name="admin", public_key=config.require("sshPublicKey"))

# user_data runs once, on the first boot. Pulumi stores it as an encrypted
# secret; fetch real secrets at boot instead of writing them here.
web = pantech.Instance(
    "web",
    name="web-1",
    plan_slug="individual",
    image_slug="ubuntu-24-04",
    region="af-abj",
    ssh_key_id=admin.id,
    user_data=user_data,
)

# 2. A custom image of a configured server. ---------------------------------

# An image is made from a stopped instance.
builder = pantech.Instance(
    "builder",
    name="image-builder",
    plan_slug="individual",
    image_slug="ubuntu-24-04",
    region="af-abj",
    ssh_key_id=admin.id,
    user_data=user_data,
    desired_state="stopped",
)

golden = pantech.Image(
    "golden",
    name="web-golden",
    description="Ubuntu 24.04 + nginx",
    source_instance_id=builder.id,
    timeouts=pantech.ImageTimeoutsArgs(create="60m"),
)

# A custom image launches only in the region it was made in.
from_image = pantech.Instance(
    "from-image",
    name="web-2",
    plan_slug="individual",
    image_id=golden.id,
    region="af-abj",
    ssh_key_id=admin.id,
)

# 3. Managed Valkey, a Redis-protocol cache, in a private network. ----------

network = pantech.Network("main", name="main", cidr="10.0.0.0/16")
data = pantech.Subnet("data", network_id=network.id, name="data", cidr="10.0.2.0/24")

cache = pantech.Database(
    "cache",
    name="sessions",
    engine="valkey",
    version="8",
    plan_slug="starter",
    zone_id="af-abj-2",
    subnet_id=data.id,
    access_rules=["10.0.0.0/16"],
    # "allkeys-lru" for a cache; keep the default "noeviction" for job queues.
    eviction_policy="allkeys-lru",
    # Set with: pulumi config set --secret valkeyPassword <16+ characters>
    password_wo=config.require_secret("valkeyPassword"),
    # Increase this whenever you change the password.
    password_wo_version=1,
)

# 4. Pantech Tunnel: publish a service on a private machine. ---------------

tunnel = pantech.Tunnel("app", name="my-app", description="Staff dashboard")

# A one-time login code instead of a long-lived secret.
laptop = pantech.TunnelCredential("laptop", name="dev-laptop", enrollment=True)

# 5. An HTTPS load balancer behind Cloudflare, with the WAF. ---------------

certificate = pantech.Certificate("shop", names=["shop.example.com"])

shop = pantech.LoadBalancer(
    "shop",
    name="shop",
    zone_id="af-abj-1",
    protocol="https",
    public_port=443,
    certificate_id=certificate.id,
    redirect_http=True,
    instance_ids=[web.id, from_image.id],
    # The WAF must be enabled when the load balancer is created.
    waf=pantech.LoadBalancerWafArgs(mode="detect", paranoia=1),
    # Real visitor address from Cloudflare's header; only Cloudflare may connect.
    trusted_proxies=pantech.LoadBalancerTrustedProxiesArgs(preset="cloudflare"),
    cidr_presets=["cloudflare"],
    rate_limits=[pantech.LoadBalancerRateLimitArgs(path_prefix="/login", requests=10, window_seconds=60)],
)

# 6. Monitoring and alerts (Pantech Pro): hear about many servers created. --

# Needs Pantech Pro; remove it if your organization does not have it. Each
# type is one rule per organization. Parameters left out keep their defaults.
server_burst = pantech.AlertRule(
    "servers",
    type="vm_burst",
    parameters={"count": 10},
    channels=pantech.AlertRuleChannelsArgs(email=True, inbox=True, webhook=True),
    cooldown_minutes=120,
)

pulumi.export("web_ip", web.public_ipv4)
pulumi.export("image_id", golden.id)
pulumi.export("cache_uri", cache.connection_uri)
pulumi.export("tunnel_url", tunnel.url)
pulumi.export("tunnel_run_command", tunnel.run_command)
pulumi.export("tunnel_login_code", laptop.enrollment_code)  # a secret
pulumi.export("shop_address", shop.public_ip_address)
pulumi.export("server_burst_rule", server_burst.effective_parameters)
