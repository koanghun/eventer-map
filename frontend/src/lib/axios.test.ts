import { AxiosAdapter, AxiosError } from 'axios';
import i18n from '../i18n/config';
import { toast, useToastStore } from '../store/useToastStore';
import { customInstance, setAccessToken, setSessionHandlers } from './axios';

const respondWith = (status: number, data: unknown): AxiosAdapter => async (config) => {
  const response = { data, status, statusText: '', headers: {}, config };
  throw new AxiosError('Request failed', AxiosError.ERR_BAD_RESPONSE, config, null, response);
};

describe('axios response interceptor', () => {
  beforeEach(async () => {
    useToastStore.setState({ toasts: [] });
    await i18n.changeLanguage('ko');
  });

  it('shows the DB outage message for 503 DB_UNAVAILABLE', async () => {
    await expect(
      customInstance({ url: '/events', adapter: respondWith(503, { code: 'DB_UNAVAILABLE' }) }),
    ).rejects.toBeTruthy();

    expect(useToastStore.getState().toasts.map((t) => t.message)).toEqual([
      '서버 이상! 지속되면 관리자에게 문의 주세요!',
    ]);
  });

  it('keeps the generic server error message for 5xx without a code', async () => {
    await expect(
      customInstance({ url: '/events', adapter: respondWith(500, { error: 'boom' }) }),
    ).rejects.toBeTruthy();

    expect(useToastStore.getState().toasts.map((t) => t.message)).toEqual([
      i18n.t('errors.serverError'),
    ]);
  });
});

describe('mascot location poll', () => {
  it('fails silently, unlike other requests', async () => {
    useToastStore.setState({ toasts: [] });
    const networkError: AxiosAdapter = async (config) => {
      throw new AxiosError('Network Error', AxiosError.ERR_NETWORK, config);
    };
    for (const adapter of [respondWith(500, { error: 'boom' }), networkError]) {
      await expect(customInstance({ url: '/mascot/location', adapter })).rejects.toBeTruthy();
    }
    expect(useToastStore.getState().toasts).toEqual([]);
  });
});

describe('raw server messages stay out of the UI', () => {
  const shown = () => useToastStore.getState().toasts.map((t) => t.message);
  const failWith = (status: number, data: unknown) =>
    customInstance({ url: '/events', adapter: respondWith(status, data) }).catch((err) => err);

  beforeEach(async () => {
    useToastStore.setState({ toasts: [] });
    await i18n.changeLanguage('ko');
  });

  it('shows the reason for a coded 403, once', async () => {
    toast.apiError(await failWith(403, { error: 'user is banned', code: 'USER_BANNED' }), '실패');
    expect(shown()).toEqual([i18n.t('errors.api.USER_BANNED')]);
  });

  it('shows the generic message for a 403 without a code', async () => {
    await failWith(403, { error: 'forbidden' });
    expect(shown()).toEqual([i18n.t('errors.accessDenied')]);
  });

  it('shows the screen fallback for a 400 without a code', async () => {
    toast.apiError(await failWith(400, { error: 'valid venueId is required' }), '이벤트 등록에 실패했습니다.');
    expect(shown()).toEqual(['이벤트 등록에 실패했습니다.']);
  });

  it('shows the reason for a coded 409', async () => {
    toast.apiError(await failWith(409, { error: 'x', code: 'ENTITY_IN_USE' }), '실패');
    expect(shown()).toEqual([i18n.t('errors.api.ENTITY_IN_USE')]);
  });
});

describe('axios 401 session refresh', () => {
  // Succeeds only for the given token; anything else gets 401 like the backend's requireUserID.
  const acceptsToken = (validToken: string): AxiosAdapter => async (config) => {
    if (config.headers.Authorization === `Bearer ${validToken}`) {
      return { data: 'ok', status: 200, statusText: '', headers: {}, config };
    }
    return respondWith(401, { error: 'user not authenticated' })(config);
  };

  afterEach(() => {
    setSessionHandlers(null);
    setAccessToken(null);
  });

  it('refreshes once for concurrent 401s and retries with the new token', async () => {
    setAccessToken('expired');
    const refresh = jest.fn().mockResolvedValue('fresh');
    const onExpired = jest.fn();
    setSessionHandlers({ refresh, onExpired });

    const adapter = acceptsToken('fresh');
    await expect(
      Promise.all([
        customInstance({ url: '/artists/1/profile-image-requests', method: 'POST', adapter }),
        customInstance({ url: '/users/me', adapter }),
      ]),
    ).resolves.toEqual(['ok', 'ok']);

    expect(refresh).toHaveBeenCalledTimes(1);
    expect(onExpired).not.toHaveBeenCalled();
  });

  it('expires the session when the refresh fails', async () => {
    setAccessToken('expired');
    const refresh = jest.fn(() => customInstance<string>({ url: '/auth/refresh', method: 'POST', adapter: respondWith(401, {}) }));
    const onExpired = jest.fn();
    setSessionHandlers({ refresh, onExpired });

    const adapter = acceptsToken('fresh');
    await expect(customInstance({ url: '/users/me', adapter })).rejects.toBeTruthy();
    expect(onExpired).toHaveBeenCalledTimes(1);

    // The cleared token must not be sent again.
    await expect(customInstance({ url: '/users/me', adapter })).rejects.toBeTruthy();
    expect(refresh).toHaveBeenCalledTimes(1);
  });

  it('does not send the expired access token to the refresh endpoint', async () => {
    setAccessToken('expired');
    // Like the backend AuthMiddleware, reject any request that carries the expired Bearer.
    const refreshAdapter: AxiosAdapter = async (config) =>
      config.headers.Authorization
        ? respondWith(401, { error: 'invalid token' })(config)
        : { data: { accessToken: 'fresh' }, status: 200, statusText: '', headers: {}, config };
    const refresh = jest.fn(async () =>
      (await customInstance<{ accessToken: string }>({ url: '/auth/refresh', method: 'POST', adapter: refreshAdapter })).accessToken,
    );
    const onExpired = jest.fn();
    setSessionHandlers({ refresh, onExpired });

    await expect(customInstance({ url: '/users/me', adapter: acceptsToken('fresh') })).resolves.toBe('ok');
    expect(onExpired).not.toHaveBeenCalled();
  });

  it('keeps the session when the refresh fails transiently', async () => {
    setAccessToken('expired');
    const refresh = jest.fn(() => customInstance<string>({ url: '/auth/refresh', method: 'POST', adapter: respondWith(503, {}) }));
    const onExpired = jest.fn();
    setSessionHandlers({ refresh, onExpired });

    await expect(customInstance({ url: '/users/me', adapter: acceptsToken('fresh') })).rejects.toBeTruthy();
    expect(onExpired).not.toHaveBeenCalled();

    // The next request tries to refresh again.
    refresh.mockImplementation(() => Promise.resolve('fresh'));
    await expect(customInstance({ url: '/users/me', adapter: acceptsToken('fresh') })).resolves.toBe('ok');
  });

  it('keeps the session when the retried request is still rejected', async () => {
    setAccessToken('expired');
    const refresh = jest.fn().mockResolvedValue('fresh');
    const onExpired = jest.fn();
    setSessionHandlers({ refresh, onExpired });

    // e.g. POST /users/me/link-google answers 401 for an invalid Google token.
    await expect(
      customInstance({ url: '/users/me/link-google', method: 'POST', adapter: respondWith(401, {}) }),
    ).rejects.toBeTruthy();
    expect(refresh).toHaveBeenCalledTimes(1);
    expect(onExpired).not.toHaveBeenCalled();
  });

  it('discards a refresh that finishes after logout', async () => {
    setAccessToken('expired');
    let resolveRefresh: (token: string) => void = () => {};
    const refresh = jest.fn(() => new Promise<string>((resolve) => { resolveRefresh = resolve; }));
    setSessionHandlers({ refresh, onExpired: jest.fn() });

    const pending = customInstance({ url: '/users/me', adapter: acceptsToken('fresh') });
    await Promise.resolve();
    setAccessToken(null); // logout while the refresh is in flight
    resolveRefresh('fresh');
    await expect(pending).rejects.toBeTruthy();

    const seen: unknown[] = [];
    await customInstance({
      url: '/events',
      adapter: async (config) => {
        seen.push(config.headers.Authorization);
        return { data: 'ok', status: 200, statusText: '', headers: {}, config };
      },
    });
    expect(seen).toEqual([undefined]);
  });

  it('does not refresh anonymous requests or auth endpoints', async () => {
    const refresh = jest.fn().mockResolvedValue('fresh');
    setSessionHandlers({ refresh, onExpired: jest.fn() });

    const adapter = acceptsToken('fresh');
    await expect(customInstance({ url: '/users/me', adapter })).rejects.toBeTruthy();

    setAccessToken('expired');
    await expect(customInstance({ url: '/auth/login', method: 'POST', adapter })).rejects.toBeTruthy();

    expect(refresh).not.toHaveBeenCalled();
  });
});
