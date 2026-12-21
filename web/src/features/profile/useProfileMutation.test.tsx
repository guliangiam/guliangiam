import { describe, expect, it, vi } from "vitest";
import { renderHook, waitFor } from "@testing-library/react";
import { App, Form } from "antd";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { HttpError } from "@/shared/api/http";
import { useProfileMutation } from "./useProfileMutation";

/**
 * DES-014 §6.2：自助资料的提交语义只在 useProfileMutation 里定义。
 * 这些用例锁定三条不可退化的行为：补丁剔除联系方式、revision 原样回传、
 * 412 走「刷新 + 不静默覆盖」路径。
 */
function wrapper(queryClient: QueryClient) {
  return ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={queryClient}>
      <App>{children}</App>
    </QueryClientProvider>
  );
}

function setup(options?: { submit?: (payload: Record<string, unknown>) => Promise<unknown> }) {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
  const profileForm = {
    resetFields: vi.fn<() => void>(),
    getFieldsError: () => [],
    setFields: vi.fn<() => void>(),
  } as unknown as ReturnType<typeof Form.useForm>[0];
  const submit = options?.submit ?? vi.fn<() => Promise<number>>(async () => 7);
  const refresh = vi.fn<() => Promise<void>>(async () => undefined);
  const onSaved = vi.fn<() => Promise<void>>(async () => undefined);

  const { result } = renderHook(
    () =>
      useProfileMutation<Record<string, unknown>, number | undefined>({
        userId: "u-1",
        revision: 3,
        submit,
        forms: [],
        primaryForm: profileForm,
        queryKey: ["user", "u-1"],
        baseline: () => ({ displayName: "Before", profile: {} }),
        refresh,
        onSaved,
        notLoadedMessage: "not loaded",
        failedMessage: () => "failed",
        conflictCopy: {
          conflict: "conflict",
          conflictWithFields: (fields) => `conflict: ${fields}`,
        },
        translateField: (field) => field.labelKey,
        fieldErrorTranslate: ((key: string) => key) as never,
      }),
    { wrapper: wrapper(queryClient) },
  );

  return { result, submit, refresh, onSaved, profileForm, queryClient };
}

describe("useProfileMutation", () => {
  it("submits a self-profile patch without contact fields and echoes the revision", async () => {
    const { result, submit, onSaved } = setup();
    await result.current.mutateAsync({
      displayName: "Demo",
      email: "a@b.c",
      phone: "13800000000",
      bio: "hi",
    });

    await waitFor(() => expect(onSaved).toHaveBeenCalledTimes(1));
    expect(submit).toHaveBeenCalledWith({ displayName: "Demo", bio: "hi", revision: 3 });
    const payload = vi.mocked(submit).mock.calls[0][0];
    expect(payload).not.toHaveProperty("email");
    expect(payload).not.toHaveProperty("phone");
  });

  it("refreshes to the latest snapshot and resets the form on 412", async () => {
    const submit = vi.fn<() => Promise<never>>(async () => {
      throw new HttpError(412, { currentRevision: 9 }, "revision mismatch");
    });
    const { result, refresh, onSaved, profileForm, queryClient } = setup({ submit });
    queryClient.setQueryData(["user", "u-1"], {
      displayName: "After",
      profile: {},
    });

    await result.current.mutateAsync({ displayName: "Mine" }).catch(() => undefined);

    await waitFor(() => expect(refresh).toHaveBeenCalledTimes(1));
    // 412 不静默覆盖：表单回到服务端最新回显，且不触发“保存成功”副作用。
    expect(profileForm.resetFields).toHaveBeenCalled();
    expect(onSaved).not.toHaveBeenCalled();
  });
});
