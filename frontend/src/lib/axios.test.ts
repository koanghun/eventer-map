import { AxiosAdapter, AxiosError } from 'axios';
import i18n from '../i18n/config';
import { useToastStore } from '../store/useToastStore';
import { customInstance } from './axios';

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
