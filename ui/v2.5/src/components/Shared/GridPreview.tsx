import React, { useRef } from "react";
import { usePreviewPlayback } from "src/hooks/previewPlayback";

type GridPreviewProps = Omit<
  React.ImgHTMLAttributes<HTMLImageElement> &
    React.VideoHTMLAttributes<HTMLVideoElement>,
  "src"
> & {
  src: string;
  video: boolean;
};

// Thumbnail or looping clip in an image grid. Thumbnails load only near the
// viewport, and clips fetch nothing until they first scroll into view, then
// play only while visible, so a 120-item page doesn't request every file.
export const GridPreview: React.FC<GridPreviewProps> = ({
  video,
  src,
  ...props
}) => {
  const ref = useRef<HTMLVideoElement>(null);
  usePreviewPlayback(ref, video, video ? src : undefined);

  if (!video) {
    return <img loading="lazy" decoding="async" src={src} {...props} />;
  }
  return (
    <video
      ref={ref}
      loop
      muted
      playsInline
      disableRemotePlayback
      preload="none"
      src={src}
      {...props}
    />
  );
};
