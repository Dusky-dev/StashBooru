import { Helmet } from "react-helmet-async";
import { Redirect, useLocation } from "react-router-dom";
import { useTitleProps } from "src/hooks/title";
import { FilteredMediaList } from "./MediaList";

export default function Media() {
  const location = useLocation();
  const titleProps = useTitleProps({ id: "media_all", defaultMessage: "All" });
  const legacyDestination =
    location.pathname === "/media/images"
      ? "/images"
      : location.pathname === "/media/videos"
        ? "/scenes"
        : undefined;

  if (legacyDestination) {
    return <Redirect to={{ ...location, pathname: legacyDestination }} />;
  }

  return (
    <>
      <Helmet defer={false} {...titleProps} />
      <FilteredMediaList />
    </>
  );
}
