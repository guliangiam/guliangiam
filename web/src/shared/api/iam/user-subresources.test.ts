import { beforeEach, describe, expect, it, vi } from "vitest";

/**
 * user.ts 的子资源 API wrapper 逐个把「URL 形状 + 方法 + 响应投影」固定下来。
 * 这里的断言都是线上契约：漏传 `organizationId` 会让平台管理员在跨租户详情页
 * 拿到 404，漏掉 `credentials: "omit"`/方法写错会让写操作静默变成读。
 */

const mockRequestDocumentJson = vi.fn<(path: string, init?: RequestInit) => Promise<unknown>>();
const mockRequestBlob = vi.fn<(path: string, init?: RequestInit) => Promise<Response>>();

vi.mock("@/shared/api/http", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/shared/api/http")>();
  return {
    ...actual,
    requestDocumentJson: (path: string, init?: RequestInit) => mockRequestDocumentJson(path, init),
    requestBlob: (path: string, init?: RequestInit) => mockRequestBlob(path, init),
  };
});

const {
  getUsers,
  getUsersPaginated,
  getUserOptions,
  createUser,
  updateUser,
  deleteUser,
  updateUserProfile,
  updateUserCollections,
  sendUserContactVerification,
  verifyUserContactVerification,
  listCustomAttributeDefinitions,
  getUserEffectivePermissions,
  recognizeUserIdentityDocument,
  registerUserFaceId,
  revokeUserFaceId,
  updateUserCredentials,
  replaceUserIdentities,
  replaceUserMfaMethods,
  updateUserPreferredMfa,
  initiateUserMfaSetup,
  sendUserMfaSetupCode,
  verifyUserMfaSetup,
  enableUserMfaSetup,
  setUserPassword,
  verifyIdentification,
  listWebAuthnCredentials,
  getWebAuthnCredential,
  renameWebAuthnCredential,
  deleteWebAuthnCredential,
  revokeWebAuthnCredential,
  deactivateWebAuthnCredential,
  restoreWebAuthnCredential,
  beginWebAuthnCredentialRegistration,
  finishWebAuthnCredentialRegistration,
  listUserTransactions,
  listUserConsents,
  revokeConsent,
  importUsers,
  importUsersFromExcel,
  uploadUsers,
  previewUsers,
  exportUsersToExcel,
  getUserCount,
  removeUserFromGroup,
  replaceUserRoleBindings,
  replaceUserGroupMemberships,
  deleteUserRoleBinding,
  deleteUserGroupMembership,
  getMaskedContact,
  unlinkIdentity,
  impersonateUser,
  exitImpersonationSession,
  listUserOrders,
  listUserPayments,
  listUserTrustedDevices,
  revokeUserTrustedDevice,
} = await import("./user");

const USER_ID = "user-1";
const ORG_ID = "org-9";

const listItem = {
  id: USER_ID,
  organizationId: ORG_ID,
  username: "bob",
  displayName: "Bob",
  avatarUrl: "",
  email: "bob@example.com",
  phone: "",
  userType: "normal-user",
  status: "active",
  isAdmin: false,
  isForbidden: false,
  createdAt: "2026-01-01T00:00:00Z",
};

const userDetail = {
  ...listItem,
  externalId: "",
  preferredMfaType: "",
  mfaSetupSummary: [],
  profile: {},
  credentialSummary: {},
  identities: [],
  mfaMethods: [],
  webauthnCredentialCount: 0,
  roleBindings: [],
  groupMemberships: [],
  consentSummary: {},
};

const webAuthnCredential = {
  id: "cred-uuid",
  credentialId: "cred-base64url",
  name: "YubiKey",
  attestationType: "none",
  transport: ["usb"],
  signCount: 3,
  aaguid: "00000000-0000-0000-0000-000000000000",
  status: "active",
  createdAt: "2026-01-01T00:00:00Z",
  updatedAt: "2026-01-01T00:00:00Z",
};

/** URL 驱动的默认应答：未单独登记的写端点在测试里不需要响应体。 */
function defaultResponse(path: string): unknown {
  if (path.includes("/webauthn-credentials/registration/begin")) {
    return {
      challenge: "c",
      challengeId: "cid",
      rpId: "iam.example.com",
      rpName: "GuliangIAM",
      userId: "dXNlcg",
      userDisplayName: "bob",
      timeout: 60000,
      userVerification: "preferred",
    };
  }
  if (path.includes("/webauthn-credentials")) return [webAuthnCredential];
  if (path.includes("/trusted-devices")) return [];
  if (path.includes("/consents")) return [];
  if (path.includes("/transactions?")) {
    return {
      items: [
        {
          id: "tx-1",
          transactionType: "recharge",
          amount: 10,
          currency: "USD",
          status: "success",
          createdAt: "2026-01-01T00:00:00Z",
        },
      ],
      page: { total: 1 },
    };
  }
  if (path.includes("/orders?")) {
    return {
      items: [
        {
          id: "order-1",
          organizationId: ORG_ID,
          name: "plan-a",
          displayName: "Plan A",
          price: 9.9,
          state: "created",
          createdAt: "2026-01-01T00:00:00Z",
          updatedAt: "2026-01-01T00:00:00Z",
        },
      ],
      page: { page: 1, pageSize: 20, total: 1 },
    };
  }
  if (path.includes("/payments?")) {
    return {
      items: [
        {
          id: "pay-1",
          organizationId: ORG_ID,
          name: "pay-a",
          displayName: "Payment A",
          state: "paid",
          price: 9.9,
          createdAt: "2026-01-01T00:00:00Z",
          updatedAt: "2026-01-01T00:00:00Z",
        },
      ],
      page: { page: 1, pageSize: 20, total: 1 },
    };
  }
  if (path.endsWith("/permissions?organizationId=org-9") || path.endsWith("/permissions")) {
    return { items: [{ resource: "users", action: "read", role: "admin" }] };
  }
  if (path.includes("/custom-attributes")) return { items: [{ name: "team", type: "string" }] };
  if (path.includes("/count")) return { count: 7 };
  if (path.includes("/masked-contact")) return { email: "b***@example.com" };
  if (path.includes("/upload/preview")) {
    return { totalRows: 1, columns: ["username"], preview: [{ username: "bob" }] };
  }
  if (path.includes("/import") || path.includes("/upload")) {
    return { total: 1, succeeded: 1, failed: 0, errors: [] };
  }
  if (path.includes("/impersonate")) return { token: "imp-token" };
  if (path.startsWith("/api/v1/users?")) {
    return { items: [listItem], page: { page: 1, pageSize: 50, total: 1 } };
  }
  if (path.includes("/mfa-setup/initiate")) return { secret: "SECRET", url: "otpauth://x" };
  if (path.endsWith("/credentials") || path.includes("/credentials?")) {
    return { status: "updated", revision: 4 };
  }
  if (path.includes("/users/")) return { ...userDetail, data: { revision: 4 } };
  return { data: { revision: 4 } };
}

function lastCall() {
  const call = mockRequestDocumentJson.mock.calls.at(-1);
  if (!call) throw new Error("no request recorded");
  return { path: call[0], init: call[1] ?? {} };
}

function bodyOf(init: RequestInit): Record<string, unknown> {
  return JSON.parse(String(init.body)) as Record<string, unknown>;
}

beforeEach(() => {
  mockRequestDocumentJson.mockReset();
  mockRequestBlob.mockReset();
  mockRequestDocumentJson.mockImplementation(async (path) => defaultResponse(path));
});

describe("user list wrappers", () => {
  it("maps the paginated envelope onto a flat page object", async () => {
    const page = await getUsersPaginated({ page: 2, pageSize: 20, search: "bo" });

    expect(page).toMatchObject({ page: 1, pageSize: 50, total: 1 });
    expect(page.items[0].username).toBe("bob");
    expect(lastCall().path).toContain("keyword=bo");
  });

  it("forwards every optional list filter instead of dropping it", async () => {
    await getUsersPaginated({
      page: 3,
      pageSize: 10,
      organizationId: ORG_ID,
      status: "active",
      userType: "normal-user",
      sortField: "createdAt",
      sortOrder: "desc",
      searchField: "email",
      searchValue: "bob@example.com",
    });

    const { path } = lastCall();
    for (const fragment of [
      "page=3",
      "pageSize=10",
      `organizationId=${ORG_ID}`,
      "status=active",
      "userType=normal-user",
      "sortField=createdAt",
      "sortOrder=desc",
      "searchField=email",
      "searchValue=bob%40example.com",
    ]) {
      expect(path).toContain(fragment);
    }
  });

  it("defaults the plain list to the first page and projects only option fields", async () => {
    const items = await getUsers();
    expect(lastCall().path).toContain("page=1");
    expect(lastCall().path).toContain("pageSize=50");
    expect(items).toHaveLength(1);

    const options = await getUserOptions(ORG_ID, "bo");
    expect(lastCall().path).toContain(`organizationId=${ORG_ID}`);
    expect(options).toEqual([{ id: USER_ID, username: "bob", displayName: "Bob" }]);
  });
});

describe("user write wrappers", () => {
  it("creates a user with a JSON body and returns the server-assigned id", async () => {
    mockRequestDocumentJson.mockResolvedValueOnce({ id: USER_ID, status: "created" });

    const result = await createUser({ username: "bob", organizationId: ORG_ID } as never);

    const { path, init } = lastCall();
    expect(path).toBe("/api/v1/users");
    expect(init.method).toBe("POST");
    expect(bodyOf(init)).toMatchObject({ username: "bob", organizationId: ORG_ID });
    expect(result).toEqual({ id: USER_ID, status: "created" });
  });

  it("carries the trusted organization on PATCH/DELETE of an existing user", async () => {
    await updateUser(USER_ID, { displayName: "Bobby" }, ORG_ID);
    expect(lastCall().path).toBe(`/api/v1/users/${USER_ID}?organizationId=${ORG_ID}`);
    expect(lastCall().init.method).toBe("PATCH");
    expect(bodyOf(lastCall().init)).toEqual({ displayName: "Bobby" });

    await deleteUser(USER_ID, ORG_ID);
    expect(lastCall().path).toBe(`/api/v1/users/${USER_ID}?organizationId=${ORG_ID}`);
    expect(lastCall().init.method).toBe("DELETE");
  });

  it("omits the organization query when no target organization is given", async () => {
    await deleteUser(USER_ID);
    expect(lastCall().path).toBe(`/api/v1/users/${USER_ID}`);
  });

  it("updates profile and JSONB collections through their own sub-resources", async () => {
    await updateUserProfile(USER_ID, { nickname: "Bobby" } as never, ORG_ID);
    expect(lastCall().path).toBe(`/api/v1/users/${USER_ID}/profile?organizationId=${ORG_ID}`);
    expect(lastCall().init.method).toBe("PUT");

    await updateUserCollections(USER_ID, { addresses: [] } as never, ORG_ID);
    expect(lastCall().path).toBe(`/api/v1/users/${USER_ID}/collections?organizationId=${ORG_ID}`);
    expect(lastCall().init.method).toBe("PATCH");
    expect(bodyOf(lastCall().init)).toEqual({ addresses: [] });
  });

  it("sends the captcha answer together with the contact verification code request", async () => {
    mockRequestDocumentJson.mockResolvedValueOnce({ ticketId: "t-1", expiresIn: 300 });

    await sendUserContactVerification(
      USER_ID,
      "email",
      ORG_ID,
      { captchaId: "cap-1", token: "cap-token" },
      "bob@example.com",
      "86",
    );

    expect(lastCall().path).toBe(
      `/api/v1/users/${USER_ID}/contact-verification/send?organizationId=${ORG_ID}`,
    );
    expect(bodyOf(lastCall().init)).toEqual({
      channel: "email",
      destination: "bob@example.com",
      countryCode: "86",
      captchaId: "cap-1",
      captchaToken: "cap-token",
    });

    await verifyUserContactVerification(USER_ID, "email", "123456", ORG_ID);
    expect(lastCall().path).toBe(
      `/api/v1/users/${USER_ID}/contact-verification/verify?organizationId=${ORG_ID}`,
    );
    expect(bodyOf(lastCall().init)).toEqual({ channel: "email", code: "123456" });
  });

  it("falls back to an empty collection when custom attributes are absent", async () => {
    mockRequestDocumentJson.mockResolvedValueOnce({});
    await expect(listCustomAttributeDefinitions(ORG_ID)).resolves.toEqual([]);
    expect(lastCall().path).toBe(`/api/v1/users/custom-attributes?organizationId=${ORG_ID}`);
  });

  it("expands effective permissions and rejects a malformed payload", async () => {
    await expect(getUserEffectivePermissions(USER_ID, ORG_ID)).resolves.toEqual([
      { resource: "users", action: "read", role: "admin" },
    ]);

    mockRequestDocumentJson.mockResolvedValueOnce({ items: [{ resource: "users" }] });
    await expect(getUserEffectivePermissions(USER_ID, ORG_ID)).rejects.toThrow(Error);
  });

  it("uploads identity documents as multipart without a JSON content type", async () => {
    mockRequestDocumentJson.mockResolvedValueOnce({ name: "Bob" });
    const file = new File(["x"], "id.png", { type: "image/png" });

    const fields = await recognizeUserIdentityDocument(
      USER_ID,
      { documentType: "id_card", file, side: "front" },
      ORG_ID,
    );

    const { path, init } = lastCall();
    expect(path).toBe(
      `/api/v1/users/${USER_ID}/identity-documents/recognize?organizationId=${ORG_ID}`,
    );
    expect(init.method).toBe("POST");
    const form = init.body as FormData;
    expect(form).toBeInstanceOf(FormData);
    expect(form.get("documentType")).toBe("id_card");
    expect(form.get("side")).toBe("front");
    expect((form.get("file") as File).name).toBe("id.png");
    expect(fields).toEqual({ name: "Bob" });
  });

  it("registers a face template and revokes it through the same sub-resource", async () => {
    mockRequestDocumentJson.mockResolvedValueOnce({ id: "face-1" });
    const file = new File(["x"], "face.png", { type: "image/png" });

    await expect(registerUserFaceId(USER_ID, { file, providerId: "p1" }, ORG_ID)).resolves.toEqual({
      id: "face-1",
    });
    expect((lastCall().init.body as FormData).get("providerId")).toBe("p1");

    mockRequestDocumentJson.mockResolvedValueOnce(undefined);
    await revokeUserFaceId(USER_ID, ORG_ID);
    expect(lastCall().path).toBe(`/api/v1/users/${USER_ID}/faceids?organizationId=${ORG_ID}`);
    expect(lastCall().init.method).toBe("DELETE");
  });

  it("rejects a credentials response that is not the documented `updated` shape", async () => {
    mockRequestDocumentJson.mockResolvedValueOnce({ status: "updated", revision: 2 });
    await expect(
      updateUserCredentials(USER_ID, { password: "x" } as never, ORG_ID),
    ).resolves.toEqual({ status: "updated", revision: 2 });

    mockRequestDocumentJson.mockResolvedValueOnce({ status: "unexpected" });
    await expect(updateUserCredentials(USER_ID, { password: "x" } as never)).rejects.toThrow(Error);
  });

  it("wraps identity and MFA replacements in an `items` array", async () => {
    await replaceUserIdentities(USER_ID, [{ providerId: "p1" }] as never, ORG_ID);
    expect(bodyOf(lastCall().init)).toEqual({ items: [{ providerId: "p1" }] });

    await replaceUserMfaMethods(USER_ID, 3, [{ mfaType: "totp" }] as never, ORG_ID);
    expect(bodyOf(lastCall().init)).toEqual({ revision: 3, items: [{ mfaType: "totp" }] });
  });

  it("includes the step-up challenge only when the caller supplies it", async () => {
    await replaceUserMfaMethods(USER_ID, 3, [], ORG_ID, "  ");
    expect(bodyOf(lastCall().init)).not.toHaveProperty("stepUpChallengeId");

    await replaceUserMfaMethods(USER_ID, 3, [], ORG_ID, "step-1");
    expect(bodyOf(lastCall().init)).toMatchObject({ stepUpChallengeId: "step-1" });
  });

  it("keeps the preferred-MFA and MFA setup endpoints separate", async () => {
    await updateUserPreferredMfa(USER_ID, { mfaType: "totp" } as never, ORG_ID);
    expect(lastCall().path).toBe(`/api/v1/users/${USER_ID}/preferred-mfa?organizationId=${ORG_ID}`);

    mockRequestDocumentJson.mockResolvedValueOnce({ secret: "S" });
    await expect(
      initiateUserMfaSetup(USER_ID, { mfaType: "totp" } as never, ORG_ID),
    ).resolves.toEqual({ secret: "S" });

    mockRequestDocumentJson.mockResolvedValueOnce({ ticketId: "t" });
    await sendUserMfaSetupCode(USER_ID, { mfaType: "sms" }, ORG_ID);
    expect(bodyOf(lastCall().init)).toEqual({ mfaType: "sms" });

    await verifyUserMfaSetup(USER_ID, { mfaType: "sms", code: "1" } as never, ORG_ID);
    await enableUserMfaSetup(USER_ID, { mfaType: "sms", code: "1" } as never, ORG_ID);
    expect(lastCall().path).toBe(
      `/api/v1/users/${USER_ID}/mfa-setup/enable?organizationId=${ORG_ID}`,
    );
  });

  it("omits the reset reason from the body when the operator gives none", async () => {
    await setUserPassword(USER_ID, "Pw@12345", undefined, ORG_ID);
    expect(bodyOf(lastCall().init)).toEqual({ password: "Pw@12345" });

    await setUserPassword(USER_ID, "Pw@12345", "ticket-42", ORG_ID);
    expect(bodyOf(lastCall().init)).toEqual({ password: "Pw@12345", reason: "ticket-42" });
  });

  it("posts the verification payload only when one is supplied", async () => {
    mockRequestDocumentJson.mockResolvedValueOnce({ status: "pending" });
    await verifyIdentification(USER_ID, ORG_ID);
    expect(lastCall().init).not.toHaveProperty("body");

    mockRequestDocumentJson.mockResolvedValueOnce({ status: "pending" });
    await verifyIdentification(USER_ID, ORG_ID, { metaInfo: "{}" } as never);
    expect(bodyOf(lastCall().init)).toEqual({ metaInfo: "{}" });
  });
});

describe("user WebAuthn admin wrappers", () => {
  it("lists credentials with a no-store read so a write is not masked by HTTP cache", async () => {
    const credentials = await listWebAuthnCredentials(USER_ID, ORG_ID);

    expect(credentials[0].credentialId).toBe("cred-base64url");
    expect(lastCall().path).toBe(
      `/api/v1/users/${USER_ID}/webauthn-credentials?organizationId=${ORG_ID}`,
    );
    expect(lastCall().init).toMatchObject({ cache: "no-store" });
  });

  it("addresses one credential by its base64url credentialId, never the display UUID", async () => {
    mockRequestDocumentJson.mockResolvedValue(webAuthnCredential);

    await getWebAuthnCredential(USER_ID, "cred-base64url", ORG_ID);
    expect(lastCall().path).toBe(
      `/api/v1/users/${USER_ID}/webauthn-credentials/cred-base64url?organizationId=${ORG_ID}`,
    );
    expect(lastCall().init).toMatchObject({ cache: "no-store" });

    await renameWebAuthnCredential(USER_ID, "cred-base64url", "Backup key", ORG_ID);
    expect(bodyOf(lastCall().init)).toEqual({ name: "Backup key" });
    expect(lastCall().path).toContain("/rename?organizationId=");

    await deleteWebAuthnCredential(USER_ID, "cred-base64url", ORG_ID);
    expect(lastCall().init.method).toBe("DELETE");

    for (const action of [
      revokeWebAuthnCredential,
      deactivateWebAuthnCredential,
      restoreWebAuthnCredential,
    ]) {
      await action(USER_ID, "cred-base64url", ORG_ID);
      expect(lastCall().init.method).toBe("POST");
      expect(lastCall().path).toContain("cred-base64url");
    }
  });

  it("begins on-behalf registration and rejects an incomplete challenge", async () => {
    const challenge = await beginWebAuthnCredentialRegistration(USER_ID, "YubiKey", ORG_ID);
    expect(challenge.challengeId).toBe("cid");
    expect(bodyOf(lastCall().init)).toEqual({ name: "YubiKey" });

    await beginWebAuthnCredentialRegistration(USER_ID, undefined, ORG_ID);
    expect(bodyOf(lastCall().init)).toEqual({ name: "" });

    mockRequestDocumentJson.mockResolvedValueOnce({ challenge: "c" });
    await expect(beginWebAuthnCredentialRegistration(USER_ID)).rejects.toThrow(Error);
  });

  it("finishes registration and returns the persisted credential", async () => {
    mockRequestDocumentJson.mockResolvedValueOnce(webAuthnCredential);

    const credential = await finishWebAuthnCredentialRegistration(
      USER_ID,
      { challengeId: "cid", clientDataJSON: "x" } as never,
      ORG_ID,
    );

    expect(credential.name).toBe("YubiKey");
    expect(lastCall().path).toBe(
      `/api/v1/users/${USER_ID}/webauthn-credentials/registration/finish?organizationId=${ORG_ID}`,
    );
  });
});

describe("user sub-resource reads", () => {
  it("projects transactions onto items + total", async () => {
    await expect(listUserTransactions(USER_ID, 2, 10, ORG_ID)).resolves.toEqual({
      items: [
        {
          id: "tx-1",
          transactionType: "recharge",
          amount: 10,
          currency: "USD",
          status: "success",
          createdAt: "2026-01-01T00:00:00Z",
        },
      ],
      total: 1,
    });
    expect(lastCall().path).toBe(
      `/api/v1/users/${USER_ID}/transactions?page=2&pageSize=10&organizationId=${ORG_ID}`,
    );
  });

  it("lists and revokes one consent", async () => {
    mockRequestDocumentJson.mockResolvedValueOnce([
      {
        id: "consent-1",
        applicationId: "app-1",
        grantedScopes: ["openid"],
        createdAt: "2026-01-01T00:00:00Z",
      },
    ]);
    const consents = await listUserConsents(USER_ID, ORG_ID);
    expect(consents[0].grantedScopes).toEqual(["openid"]);

    await revokeConsent(USER_ID, "consent-1", ORG_ID);
    expect(lastCall().init.method).toBe("DELETE");
    expect(lastCall().path).toContain("/consents/consent-1?organizationId=");
  });

  it("keeps order and payment paging metadata intact", async () => {
    await expect(listUserOrders(USER_ID, ORG_ID, 2, 5)).resolves.toMatchObject({
      page: 1,
      pageSize: 20,
      total: 1,
    });
    expect(lastCall().path).toContain("page=2&pageSize=5");

    await expect(listUserPayments(USER_ID, ORG_ID)).resolves.toMatchObject({ total: 1 });
  });

  it("returns an empty trusted-device list when the server answers with null", async () => {
    mockRequestDocumentJson.mockResolvedValueOnce(null);
    await expect(listUserTrustedDevices(USER_ID, ORG_ID)).resolves.toEqual([]);

    await revokeUserTrustedDevice(USER_ID, "dev-1", ORG_ID);
    expect(lastCall().init.method).toBe("DELETE");
    expect(lastCall().path).toBe(
      `/api/v1/users/${USER_ID}/trusted-devices/dev-1?organizationId=${ORG_ID}`,
    );
  });

  it("reads masked contact information for the reset flow", async () => {
    await expect(getMaskedContact(USER_ID)).resolves.toEqual({ email: "b***@example.com" });
    expect(lastCall().path).toBe(`/api/v1/users/${USER_ID}/masked-contact`);
  });
});

describe("user bulk import/export", () => {
  it("imports a JSON array of users", async () => {
    await expect(importUsers([{ username: "bob" }] as never)).resolves.toEqual({
      total: 1,
      succeeded: 1,
      failed: 0,
      errors: [],
    });
    expect(bodyOf(lastCall().init)).toEqual({ users: [{ username: "bob" }] });
  });

  it("posts the spreadsheet as multipart with the organization in the query", async () => {
    const file = new File(["x"], "users.xlsx");

    await importUsersFromExcel(file, ORG_ID);
    expect(lastCall().path).toBe(`/api/v1/users/upload?organizationId=${ORG_ID}`);
    expect((lastCall().init.body as FormData).get("file")).toBeInstanceOf(File);

    await uploadUsers(file);
    expect(lastCall().path).toBe("/api/v1/users/upload");
    expect(mockRequestDocumentJson).toHaveBeenCalledTimes(2);
  });

  it("previews without importing", async () => {
    await expect(previewUsers(new File(["x"], "users.xlsx"))).resolves.toEqual({
      totalRows: 1,
      columns: ["username"],
      preview: [{ username: "bob" }],
    });
    expect(lastCall().path).toBe("/api/v1/users/upload/preview");
  });

  it("downloads the export as a blob and uses the server file name", async () => {
    const anchor = { href: "", download: "", click: vi.fn<() => void>() };
    const createElement = vi
      .spyOn(document, "createElement")
      .mockReturnValue(anchor as unknown as HTMLElement);
    const appendChild = vi.spyOn(document.body, "appendChild").mockImplementation((node) => node);
    const removeChild = vi.spyOn(document.body, "removeChild").mockImplementation((node) => node);
    const createObjectURL = vi.fn<(blob: Blob) => string>(() => "blob:x");
    const revokeObjectURL = vi.fn<(url: string) => void>();
    Object.assign(URL, { createObjectURL, revokeObjectURL });
    mockRequestBlob.mockResolvedValueOnce({
      blob: async () => new Blob(["x"]),
      headers: { get: () => 'attachment; filename="users-2026.xlsx"' },
    } as unknown as Response);

    await exportUsersToExcel(ORG_ID);

    expect(mockRequestBlob.mock.calls.at(-1)?.[0]).toBe(
      `/api/v1/users/export?organizationId=${ORG_ID}`,
    );
    expect(anchor.download).toBe("users-2026.xlsx");
    expect(anchor.click).toHaveBeenCalledTimes(1);
    expect(revokeObjectURL).toHaveBeenCalledWith("blob:x");

    createElement.mockRestore();
    appendChild.mockRestore();
    removeChild.mockRestore();
  });

  it("falls back to a dated export file name when the header is missing", async () => {
    const anchor = { href: "", download: "", click: vi.fn<() => void>() };
    const createElement = vi
      .spyOn(document, "createElement")
      .mockReturnValue(anchor as unknown as HTMLElement);
    const appendChild = vi.spyOn(document.body, "appendChild").mockImplementation((node) => node);
    const removeChild = vi.spyOn(document.body, "removeChild").mockImplementation((node) => node);
    Object.assign(URL, {
      createObjectURL: () => "blob:y",
      revokeObjectURL: () => undefined,
    });
    mockRequestBlob.mockResolvedValueOnce({
      blob: async () => new Blob(["x"]),
      headers: { get: () => null },
    } as unknown as Response);

    await exportUsersToExcel();

    expect(mockRequestBlob.mock.calls.at(-1)?.[0]).toBe("/api/v1/users/export");
    expect(anchor.download).toMatch(/^users_export_\d{4}-\d{2}-\d{2}\.xlsx$/);

    createElement.mockRestore();
    appendChild.mockRestore();
    removeChild.mockRestore();
  });

  it("reads the user count from the dedicated endpoint", async () => {
    await expect(getUserCount(ORG_ID)).resolves.toBe(7);
    expect(lastCall().path).toBe(`/api/v1/users/count?organizationId=${ORG_ID}`);
  });
});

describe("user relationship wrappers", () => {
  it("removes a group membership and replaces role/group bindings", async () => {
    await removeUserFromGroup(USER_ID, "group-1");
    expect(bodyOf(lastCall().init)).toEqual({ groupId: "group-1" });

    await replaceUserRoleBindings(USER_ID, [{ roleId: "role-1" }], ORG_ID);
    expect(lastCall().path).toBe(`/api/v1/users/${USER_ID}/role-bindings?organizationId=${ORG_ID}`);
    expect(bodyOf(lastCall().init)).toEqual({ items: [{ roleId: "role-1" }] });

    await replaceUserGroupMemberships(USER_ID, [{ groupId: "group-1" }], ORG_ID);
    expect(bodyOf(lastCall().init)).toEqual({ items: [{ groupId: "group-1" }] });

    await deleteUserRoleBinding(USER_ID, "role-1");
    expect(lastCall().init.method).toBe("DELETE");

    await deleteUserGroupMembership(USER_ID, "group-1");
    expect(lastCall().init.method).toBe("DELETE");
  });

  it("unlinks an identity and exits impersonation through the auth face", async () => {
    await unlinkIdentity(USER_ID, "prov-1", "oauth");
    expect(bodyOf(lastCall().init)).toEqual({ providerId: "prov-1", identityType: "oauth" });

    await exitImpersonationSession();
    expect(lastCall().path).toBe("/api/v1/auth/exit-impersonate");
    expect(lastCall().init.method).toBe("POST");
  });

  it("validates the impersonation token response", async () => {
    await expect(impersonateUser(USER_ID)).resolves.toEqual({ token: "imp-token" });

    mockRequestDocumentJson.mockResolvedValueOnce({});
    await expect(impersonateUser(USER_ID)).rejects.toThrow(Error);
  });
});
