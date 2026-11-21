import { getApiBaseUrl } from './config';
import { requestV1 } from './v1Request';

/** 可管理素材的官方 QQ 机器人（对应一个 endpoint）。 */
export type OfficialQQMediaBot = {
  id: string;
  name: string;
  appId: string;
};

/** 一张已上传的 Markdown 图片素材。width/height 是后端上传时补记的，可能缺失。 */
export type OfficialQQMediaImage = {
  imageId: string;
  /** qqbot-media://image/v1/<token> */
  url: string;
  fileName: string;
  width?: number;
  height?: number;
  createdAt?: number;
  expiresAt?: number;
  /** 平台给的短时效预览地址，只用于展示，不要持久化。 */
  previewUrl?: string;
  /** 后端上传时在本地留的缩略图，预览优先用它（不受平台链接过期影响）。 */
  hasThumb?: boolean;
};

export type OfficialQQMediaList = {
  bots: OfficialQQMediaBot[];
  endpointId: string;
  images: OfficialQQMediaImage[];
  total: number;
  nextCursor: string;
};

export async function fetchOfficialQQMediaImages(
  params: { endpointId?: string; cursor?: string } = {}
): Promise<OfficialQQMediaList> {
  const data = await requestV1<{
    bots?: OfficialQQMediaBot[];
    endpointId?: string;
    images?: OfficialQQMediaImage[];
    total?: number;
    nextCursor?: string;
  }>('get', '/sd-api/official-qq/media-images', {
    params: { endpointId: params.endpointId || undefined, cursor: params.cursor || undefined },
    fallbackError: '加载图片列表失败',
  });
  return {
    bots: (data.bots ?? []).filter(bot => !!bot?.id),
    endpointId: data.endpointId ?? '',
    images: (data.images ?? []).filter(item => !!item?.imageId && !!item?.url),
    total: data.total ?? 0,
    nextCursor: data.nextCursor ?? '',
  };
}

/**
 * 本地缩略图地址。
 *
 * 平台返回的 `preview_url` 是 COS 预签名直链，隔一天就会失效（列表接口给的还是
 * 上传时那一条），直接当 `<img>` 源会导致整页裂图；缩略图是上传时后端自己留的副本。
 * `<img>` 不能带请求头，所以令牌同样拼进查询串。
 */
export function officialQQMediaThumbURL(
  imageId: string,
  endpointId: string,
  token: string
): string {
  if (!imageId || !token) return '';
  const path = `/sd-api/official-qq/media-images/${encodeURIComponent(
    imageId
  )}/thumb?endpointId=${encodeURIComponent(endpointId || '')}&token=${encodeURIComponent(token)}`;
  const base = getApiBaseUrl();
  return base ? `${base}${path}` : path;
}

export async function uploadOfficialQQMediaImage(
  endpointId: string,
  file: File
): Promise<{ image: OfficialQQMediaImage; endpointId: string }> {
  const formData = new FormData();
  if (endpointId) formData.append('endpointId', endpointId);
  formData.append('file', file, file.name);
  const data = await requestV1<{ image?: OfficialQQMediaImage; endpointId?: string }>(
    'post',
    '/sd-api/official-qq/media-images',
    { formData, fallbackError: '上传图片失败' }
  );
  if (!data.image) throw new Error('上传失败：服务端没有返回图片信息');
  return { image: data.image, endpointId: data.endpointId ?? endpointId };
}

export async function deleteOfficialQQMediaImage(
  endpointId: string,
  imageId: string
): Promise<void> {
  await requestV1('delete', `/sd-api/official-qq/media-images/${encodeURIComponent(imageId)}`, {
    params: { endpointId: endpointId || undefined },
    fallbackError: '删除图片失败',
  });
}
