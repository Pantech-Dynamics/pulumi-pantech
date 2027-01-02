import * as fs from "fs";
import * as pulumi from "@pulumi/pulumi";
import * as pantech from "@pantechdynamic/pulumi";

const config = new pulumi.Config();

// ---------------------------------------------------------------------------
// 1. A web server configured on first boot with user data.
// ---------------------------------------------------------------------------

// The SSH key you log in with. Images have no password login.
const admin = new pantech.SshKey("admin", {
    name: "admin",
    publicKey: config.require("sshPublicKey"),
});

// userData runs once, on the first boot, after Pantech's own setup. Pulumi
// stores it as an encrypted secret, but anyone who can decrypt the stack's
// state can read it: fetch real secrets at boot instead of writing them here.
const web = new pantech.Instance("web", {
    name: "web-1",
    planSlug: "individual",
    imageSlug: "ubuntu-24-04",
    region: "af-abj",
    sshKeyId: admin.id,
    userData: fs.readFileSync("cloud-init.yaml", "utf8"),
});

// ---------------------------------------------------------------------------
// 2. A custom image of a configured server, to launch identical servers.
// ---------------------------------------------------------------------------

// Build one server, let user data set it up, and keep it stopped: an image is
// made from a stopped instance. Remove secrets and shell history before you
// image a server by hand.
const builder = new pantech.Instance("builder", {
    name: "image-builder",
    planSlug: "individual",
    imageSlug: "ubuntu-24-04",
    region: "af-abj",
    sshKeyId: admin.id,
    userData: fs.readFileSync("cloud-init.yaml", "utf8"),
    desiredState: "stopped",
});

const golden = new pantech.Image("golden", {
    name: "web-golden",
    description: "Ubuntu 24.04 + nginx",
    sourceInstanceId: builder.id,
    timeouts: { create: "60m" },
});

// A custom image launches only in the region it was made in.
const fromImage = new pantech.Instance("from-image", {
    name: "web-2",
    planSlug: "individual",
    imageId: golden.id,
    region: "af-abj",
    sshKeyId: admin.id,
});

// ---------------------------------------------------------------------------
// 3. Managed Valkey, a Redis-protocol cache, in a private network.
// ---------------------------------------------------------------------------

const network = new pantech.Network("main", { name: "main", cidr: "10.0.0.0/16" });
const data = new pantech.Subnet("data", { networkId: network.id, name: "data", cidr: "10.0.2.0/24" });

const cache = new pantech.Database("cache", {
    name: "sessions",
    engine: "valkey",
    version: "8",
    planSlug: "starter",
    zoneId: "af-abj-2",
    subnetId: data.id,
    accessRules: ["10.0.0.0/16"],
    // "allkeys-lru" for a cache; keep the default "noeviction" for job queues.
    evictionPolicy: "allkeys-lru",
    // Set with: pulumi config set --secret valkeyPassword <16+ characters>
    passwordWo: config.requireSecret("valkeyPassword"),
    // Increase this whenever you change the password.
    passwordWoVersion: 1,
});

// ---------------------------------------------------------------------------
// 4. Pantech Tunnel: publish a service on a private machine, no open ports.
// ---------------------------------------------------------------------------

const tunnel = new pantech.Tunnel("app", { name: "my-app", description: "Staff dashboard" });

// enrollment gives a one-time login code, valid 15 minutes, instead of a
// long-lived secret: the secret is then made on the machine and never enters
// Pulumi state.
const laptop = new pantech.TunnelCredential("laptop", { name: "dev-laptop", enrollment: true });

// ---------------------------------------------------------------------------
// 5. An HTTPS load balancer behind Cloudflare, with the web application firewall.
// ---------------------------------------------------------------------------

const certificate = new pantech.Certificate("shop", { names: ["shop.example.com"] });

const shop = new pantech.LoadBalancer("shop", {
    name: "shop",
    zoneId: "af-abj-1",
    protocol: "https",
    publicPort: 443,
    certificateId: certificate.id,
    redirectHttp: true,
    instanceIds: [web.id, fromImage.id],
    // The WAF must be enabled when the load balancer is created. Start in
    // "detect", review the events in the console, then switch to "block".
    waf: { mode: "detect", paranoia: 1 },
    // Read the real visitor address from Cloudflare's header, and accept
    // connections from Cloudflare only.
    trustedProxies: { preset: "cloudflare" },
    cidrPresets: ["cloudflare"],
    rateLimits: [{ pathPrefix: "/login", requests: 10, windowSeconds: 60 }],
});

// ---------------------------------------------------------------------------
// 6. Monitoring and alerts (Pantech Pro): hear about many servers created.
// ---------------------------------------------------------------------------

// Needs Pantech Pro; remove it if your organization does not have it. Each
// type is one rule per organization: import an existing one with
// `pulumi import pantech:index/alertRule:AlertRule servers vm_burst`.
// Parameters left out keep their defaults (windowMinutes is 10 here).
const serverBurst = new pantech.AlertRule("servers", {
    type: "vm_burst",
    parameters: { count: 10 },
    channels: { email: true, inbox: true, webhook: true },
    cooldownMinutes: 120,
});

export const webIp = web.publicIpv4;
export const imageId = golden.id;
export const cacheUri = cache.connectionUri;
export const tunnelUrl = tunnel.url;
export const tunnelRunCommand = tunnel.runCommand;
export const tunnelLoginCode = laptop.enrollmentCode; // a secret: pulumi stack output --show-secrets
export const shopAddress = shop.publicIpAddress;
export const serverBurstRule = serverBurst.effectiveParameters;
