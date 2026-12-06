import { describe, expect, it } from "vitest";
import { buildCertPatchPayload, type CertPatchFormValues } from "./cert-patch-payload";

const values: CertPatchFormValues = {
  displayName: "Cert",
  scope: "SSL",
  type: "SSL",
  algorithm: "RS256",
  bitSize: 2048,
  expireInYears: 1,
  certificate: "PEM",
  privateKey: "",
  authorityPublicKey: "authority",
  authorityRootPublicKey: "root",
  acmeIssuer: "issuer",
  acmeEndpoint: "https://acme.example.com",
  provider: "Aliyun",
  account: "account",
  accessKey: "access-key",
  accessSecret: "",
};

describe("buildCertPatchPayload", () => {
  it("sends cleared optional text fields as empty strings", () => {
    const payload = buildCertPatchPayload(
      {
        ...values,
        authorityPublicKey: "",
        authorityRootPublicKey: "",
        acmeIssuer: "",
        acmeEndpoint: "",
        provider: "",
        account: "",
        accessKey: "",
      },
      3,
    );

    expect(payload).toMatchObject({
      authorityPublicKey: "",
      authorityRootPublicKey: "",
      acmeIssuer: "",
      acmeEndpoint: "",
      provider: "",
      account: "",
      accessKey: "",
      revision: 3,
    });
  });

  it("omits blank write-only secrets so stored values survive", () => {
    const payload = buildCertPatchPayload(values, 3);
    expect(payload).not.toHaveProperty("privateKey");
    expect(payload).not.toHaveProperty("accessSecret");
  });

  it("sends replacement secrets only when typed", () => {
    const payload = buildCertPatchPayload(
      { ...values, privateKey: " new-private-key ", accessSecret: "new-secret" },
      3,
    );
    expect(payload.privateKey).toBe(" new-private-key ");
    expect(payload.accessSecret).toBe("new-secret");
  });
});
