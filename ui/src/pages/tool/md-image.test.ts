// @vitest-environment happy-dom
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { nextTick } from 'vue';
import { mount, type VueWrapper } from '@vue/test-utils';
import { appPinia } from '@/pinia';
import { useAuthStore } from '@/features/auth/store';
import MdImagePage from './md-image.vue';

const feedback = vi.hoisted(() => ({
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn(),
  info: vi.fn(),
}));
vi.mock('naive-ui', async original => ({
  ...(await original<typeof import('naive-ui')>()),
  useMessage: () => feedback,
}));
const clipboard = vi.hoisted(() => ({ copyText: vi.fn(async () => {}) }));
vi.mock('@/features/clipboard/copyText', () => clipboard);
vi.mock('@/features/testMode/state', async () => {
  const { ref } = await import('vue');
  return { useTestMode: () => ({ isTestMode: ref(false) }) };
});

const api = vi.hoisted(() => {
  const make = (
    imageId: string,
    fileName: string,
    extra: { width?: number; height?: number; previewUrl?: string; hasThumb?: boolean } = {}
  ) => ({
    imageId,
    url: `qqbot-media://image/v1/${imageId}`,
    fileName,
    createdAt: 1792051409,
    expiresAt: 1792656210,
    ...extra,
  });
  const images = [
    // 新上传的图：本地有缩略图
    make('img1', 'kline.png', {
      width: 800,
      height: 400,
      previewUrl: 'https://example.myqcloud.com/a.png',
      hasThumb: true,
    }),
    // 老图片：没有本地缩略图，只能回退平台临时链接
    make('img2', 'banner.jpg', { previewUrl: 'https://example.myqcloud.com/b.png' }),
  ];
  return {
    fetchOfficialQQMediaImages: vi.fn(async () => ({
      bots: [{ id: 'ep1', name: '素材机器人', appId: 'app1' }],
      endpointId: 'ep1',
      images: images.map(image => ({ ...image })),
      total: 2,
      nextCursor: '',
    })),
    uploadOfficialQQMediaImage: vi.fn(async () => ({
      image: make('img3', 'new.png', { width: 100, height: 200 }),
      endpointId: 'ep1',
    })),
    deleteOfficialQQMediaImage: vi.fn(async () => {}),
    officialQQMediaThumbURL: (imageId: string, endpointId: string, token: string) =>
      `/sd-api/official-qq/media-images/${imageId}/thumb?endpointId=${endpointId}&token=${token}`,
  };
});
vi.mock('@/api/officialQQMedia', () => api);

let wrapper: VueWrapper | undefined;

function mountPage() {
  wrapper = mount(MdImagePage, {
    attachTo: document.body,
    global: {
      plugins: [appPinia],
      stubs: { PageHeader: true },
    },
  });
  return wrapper;
}

function findButton(text: string) {
  return wrapper!.findAll('button').find(button => button.text().trim() === text);
}

beforeEach(() => {
  useAuthStore(appPinia).setAccessToken('md-image-test');
  useAuthStore(appPinia).finishInitialization();
});

afterEach(async () => {
  wrapper?.unmount();
  useAuthStore(appPinia).clearAccessToken();
  await nextTick();
  vi.clearAllMocks();
});

it('列出素材并通过「复制 Markdown」自动带宽高', async () => {
  mountPage();
  await vi.waitFor(() => expect(wrapper!.findAll('.md-image-item')).toHaveLength(2));

  const text = wrapper!.text();
  expect(text).toContain('2/100');
  expect(text).toContain('800 × 400');
  expect(text).toContain('未知');

  const copyButtons = wrapper!.findAll('button').filter(b => b.text().trim() === '复制 Markdown');
  expect(copyButtons).toHaveLength(2);

  await copyButtons[0]!.trigger('click');
  await vi.waitFor(() =>
    expect(clipboard.copyText).toHaveBeenCalledWith(
      '![kline #800px #400px](qqbot-media://image/v1/img1)'
    )
  );

  await copyButtons[1]!.trigger('click');
  await vi.waitFor(() =>
    expect(clipboard.copyText).toHaveBeenCalledWith('![banner](qqbot-media://image/v1/img2)')
  );
});

it('没拿到登录 token 时不请求，解锁后自动加载', async () => {
  useAuthStore(appPinia).clearAccessToken();
  mountPage();
  await vi.waitFor(() => expect(wrapper!.text()).toContain('还没有上传图片'));
  expect(api.fetchOfficialQQMediaImages).not.toHaveBeenCalled();

  useAuthStore(appPinia).setAccessToken('md-image-test');
  await vi.waitFor(() => expect(api.fetchOfficialQQMediaImages).toHaveBeenCalled());
});

it('没有图片时给出空状态', async () => {
  api.fetchOfficialQQMediaImages.mockResolvedValueOnce({
    bots: [],
    endpointId: '',
    images: [],
    total: 0,
    nextCursor: '',
  });
  mountPage();
  await vi.waitFor(() => expect(api.fetchOfficialQQMediaImages).toHaveBeenCalled());
  await vi.waitFor(() => expect(wrapper!.text()).toContain('还没有上传图片'));
});

it('预览优先用后端本地缩略图；没有缩略图的老图片才回退平台临时链接', async () => {
  mountPage();
  await vi.waitFor(() => expect(wrapper!.findAll('.md-image-item')).toHaveLength(2));

  const srcs = wrapper!.findAll('.md-image-thumb img').map(img => img.attributes('src') ?? '');
  expect(srcs).toHaveLength(2);
  // 平台的 preview_url 会过期，必须优先用本地缩略图
  expect(srcs[0]).toContain('/official-qq/media-images/img1/thumb?');
  expect(srcs[0]).not.toContain('myqcloud.com');
  // 老图片没有本地副本，仍走平台链接的代理
  expect(srcs[1]).toContain('/sd-api/chat-console/media?url=');
});

it('预览加载失败时逐级回退，最后退回占位图标而不是裂图', async () => {
  mountPage();
  await vi.waitFor(() => expect(wrapper!.findAll('.md-image-thumb img')).toHaveLength(2));

  const firstThumb = () => wrapper!.findAll('.md-image-thumb img')[0]!;
  // 本地缩略图坏了：退回平台临时预览链接
  await firstThumb().trigger('error');
  await nextTick();
  expect(firstThumb().attributes('src')).toContain('/sd-api/chat-console/media?url=');

  // 平台链接也失效（预签名过期就是这种情况）：不再留裂图，显示占位图标
  await firstThumb().trigger('error');
  await nextTick();
  const thumb = wrapper!.findAll('.md-image-thumb')[0]!;
  expect(thumb.find('img').exists()).toBe(false);
  expect(thumb.find('.md-image-thumb-fallback').exists()).toBe(true);
});