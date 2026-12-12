import Axios, { AxiosError, AxiosRequestConfig, InternalAxiosRequestConfig } from 'axios';
import i18n from '../i18n/config';
import { toast } from '../store/useToastStore';
import { getLocalizedApiError } from './apiError';

const AXIOS_INSTANCE = Axios.create({
  baseURL: process.env.REACT_APP_API_URL || 'http://localhost:8080',
  withCredentials: true, // Send HttpOnly cookies (refreshToken)
  // OpenAPI form/explode 배열 쿼리 (category=LIVE&category=EXHIBITION). axios 기본값은 category[]=... 이라 서버가 읽지 못한다.
  paramsSerializer: { indexes: null },
});

// In-memory storage for access token
let accessToken: string | null = null;
// Bumped on login/logout so a refresh that finishes afterwards cannot resurrect the old session.
let sessionGeneration = 0;

export const setAccessToken = (token: string | null) => {
  accessToken = token;
  sessionGeneration++;
};

export type SessionHandlers = {
  refresh: () => Promise<string>;
  onExpired: () => void;
};

let sessionHandlers: SessionHandlers | null = null;
let refreshInFlight: Promise<boolean> | null = null;

export const setSessionHandlers = (handlers: SessionHandlers | null) => {
  sessionHandlers = handlers;
};

const expireSession = (handlers: SessionHandlers) => {
  accessToken = null;
  handlers.onExpired();
};

// Single-flight: concurrent 401s share one refresh call.
const refreshSession = (handlers: SessionHandlers): Promise<boolean> => {
  const generation = sessionGeneration;
  refreshInFlight ??= handlers
    .refresh()
    .then((token) => {
      if (generation !== sessionGeneration) return false;
      accessToken = token;
      return true;
    })
    .catch((err) => {
      if (generation !== sessionGeneration) return false;
      // Transient failures (5xx, network) keep the session for a later retry.
      if (Axios.isAxiosError(err) && err.response?.status === 401) {
        expireSession(handlers);
      }
      return false;
    })
    .finally(() => {
      refreshInFlight = null;
    });
  return refreshInFlight;
};

type RetriableConfig = InternalAxiosRequestConfig & { _authRetried?: boolean };

const retryWithRefreshedToken = async (config: RetriableConfig, error: AxiosError, handlers: SessionHandlers) => {
  // A 401 after a successful refresh is not a session problem (e.g. a rejected Google token).
  if (config._authRetried || !accessToken) throw error;
  config._authRetried = true;
  // Skip the refresh when another request already rotated the token.
  if (config.headers.Authorization === `Bearer ${accessToken}` && !(await refreshSession(handlers))) {
    throw error;
  }
  return AXIOS_INSTANCE(config);
};

// Request interceptor to add the bearer token and current language
AXIOS_INSTANCE.interceptors.request.use(
  (config) => {
      if (config.headers) {
        // /auth/* authenticates by cookie or body; an expired Bearer would make AuthMiddleware reject it.
        if (accessToken && !config.url?.startsWith('/auth/')) {
          config.headers.Authorization = `Bearer ${accessToken}`;
        }
        if (i18n.language) {
          config.headers['Accept-Language'] = i18n.language;
        }
      }
      return config;
    },
    (error) => {
      return Promise.reject(error);
    }
);

// Response interceptor to handle errors globally
AXIOS_INSTANCE.interceptors.response.use(
  (response) => {
    return response;
  },
  (error: AxiosError) => {
    // Ignore requests cancelled via AbortSignal (TanStack Query v5) or CancelToken
    if (
      Axios.isCancel(error) ||
      error.code === 'ERR_CANCELED' ||
      error.name === 'CanceledError' ||
      error.name === 'AbortError' ||
      error.config?.signal?.aborted
    ) {
      return Promise.reject(error);
    }

    const status = error.response?.status;
    const requestUrl = error.config?.url || '';
    const requestMethod = (error.config?.method || 'get').toLowerCase();
    const isVenueSearchRequest = requestMethod === 'get' && requestUrl.includes('/venues/search');
    const isArtistSearchRequest = requestMethod === 'get' && requestUrl === '/artists';

    if (status === 401) {
      const config = error.config as RetriableConfig | undefined;
      if (config?.headers?.Authorization && sessionHandlers && !requestUrl.startsWith('/auth/')) {
        return retryWithRefreshedToken(config, error, sessionHandlers);
      }
    } else if (status === 403) {
      toast.error(getLocalizedApiError(error) || i18n.t('errors.accessDenied', 'Access denied.'));
      (error as any)._toastShown = true;
    } else if (requestUrl === '/mascot/location') {
      // A decorative background poll: the mascot just stays off the map.
    } else if (status === 404) {
      // Silently ignore 404s — handled by individual components
    } else if (status && status >= 500) {
      const localized = getLocalizedApiError(error);
      if (localized) {
        toast.error(localized);
      } else if (isVenueSearchRequest) {
        toast.error(i18n.t('errors.venueSearchServerError', 'A server error occurred while searching for venues. Please try again later.'));
      } else if (isArtistSearchRequest) {
        toast.error(i18n.t('errors.artistSearchServerError', 'A server error occurred while searching for performers. Please try again later.'));
      } else {
        toast.error(i18n.t('errors.serverError', 'A server error occurred. Please try again later.'));
      }
      (error as any)._toastShown = true;
    } else if (!error.response) {
      const isOffline = typeof navigator !== 'undefined' && navigator.onLine === false;
      const isTimeout = error.code === 'ECONNABORTED' || error.code === 'ETIMEDOUT';

      if (isOffline) {
        toast.error(i18n.t('errors.networkError', 'Please check your network connection.'));
      } else if (isTimeout) {
        toast.error(i18n.t('errors.timeoutError', 'The server request timed out. Please try again later.'));
      } else if (isVenueSearchRequest) {
        toast.error(i18n.t('errors.venueSearchConnectionError', 'Unable to connect to the venue search server. Please try again later.'));
      } else if (isArtistSearchRequest) {
        toast.error(i18n.t('errors.artistSearchConnectionError', 'Unable to connect to the performer search server. Please try again later.'));
      } else {
        toast.error(i18n.t('errors.serverUnavailable', 'Unable to connect to the server. Please try again later.'));
      }
      (error as any)._toastShown = true;
    }

    return Promise.reject(error);
  }
);

// Custom mutator for Orval
export const customInstance = <T>(config: AxiosRequestConfig, options?: AxiosRequestConfig): Promise<T> => {
  const source = Axios.CancelToken.source();
  const promise = AXIOS_INSTANCE({
    ...config,
    ...options,
    cancelToken: source.token,
  }).then(({ data }) => data);

  // @ts-ignore
  promise.cancel = () => {
    source.cancel('Query was cancelled');
  };

  return promise;
};
