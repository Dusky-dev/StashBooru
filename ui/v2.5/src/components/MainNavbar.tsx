import React, {
  useEffect,
  useRef,
  useState,
  useCallback,
  useMemo,
} from "react";
import {
  defineMessages,
  FormattedMessage,
  MessageDescriptor,
  useIntl,
} from "react-intl";
import { Badge, Nav, Navbar, Button } from "react-bootstrap";
import { IconDefinition } from "@fortawesome/fontawesome-svg-core";
import { LinkContainer } from "react-router-bootstrap";
import { Link, NavLink, useLocation, useHistory } from "react-router-dom";
import Mousetrap from "mousetrap";

import SessionUtils from "src/utils/session";
import { Icon } from "src/components/Shared/Icon";
import { useConfigurationContext } from "src/hooks/Config";
import { ManualStateContext } from "./Help/context";
import { SettingsButton } from "./SettingsButton";
import {
  faBars,
  faChartColumn,
  faCopyright,
  faFilm,
  faClone,
  faTrashAlt,
  faGlobe,
  faHeart,
  faImage,
  faImages,
  faLink,
  faMapMarkerAlt,
  faPlayCircle,
  faQuestionCircle,
  faRss,
  faSignOutAlt,
  faTag,
  faTimes,
  faUser,
  faVideo,
} from "@fortawesome/free-solid-svg-icons";
import { baseURL } from "src/core/createClient";
import { PatchComponent } from "src/patch";
import { GlobalMediaUpload } from "./Shared/GlobalMediaUpload";
import { useFollowingUnseen } from "./Following/FollowAction";
import { useFollowingEnabled } from "./Following/enabled";
import { useTrashEnabled } from "./Trash/useTrash";

interface IMenuItem {
  name: string;
  message: MessageDescriptor;
  href: string;
  icon: IconDefinition;
  hotkey: string;
  userCreatable?: boolean;
}
const messages = defineMessages({
  all: { id: "media_all", defaultMessage: "All" },
  scenes: {
    id: "scenes",
    defaultMessage: "Scenes",
  },
  images: {
    id: "images",
    defaultMessage: "Images",
  },
  groups: {
    id: "groups",
    defaultMessage: "Groups",
  },
  markers: {
    id: "markers",
    defaultMessage: "Markers",
  },
  performers: {
    id: "performers",
    defaultMessage: "Performers",
  },
  studios: {
    id: "studios",
    defaultMessage: "Studios",
  },
  tags: {
    id: "tags",
    defaultMessage: "Tags",
  },
  copyrights: {
    id: "copyrights",
    defaultMessage: "Copyrights",
  },
  galleries: {
    id: "galleries",
    defaultMessage: "Galleries",
  },
  sceneTagger: {
    id: "sceneTagger",
    defaultMessage: "Scene Tagger",
  },
  donate: {
    id: "donate",
    defaultMessage: "Donate",
  },
  statistics: {
    id: "statistics",
    defaultMessage: "Statistics",
  },
});

const allMenuItems: IMenuItem[] = [
  {
    name: "media",
    message: messages.all,
    href: "/media",
    icon: faImages,
    hotkey: "g a",
  },
  {
    name: "images",
    message: messages.images,
    href: "/images",
    icon: faImage,
    hotkey: "g i",
  },
  {
    name: "scenes",
    message: messages.scenes,
    href: "/scenes",
    icon: faPlayCircle,
    hotkey: "g s",
    userCreatable: true,
  },
  {
    name: "performers",
    message: messages.performers,
    href: "/performers",
    icon: faUser,
    hotkey: "g p",
    userCreatable: true,
  },
  {
    name: "studios",
    message: messages.studios,
    href: "/studios",
    icon: faVideo,
    hotkey: "g u",
    userCreatable: true,
  },
  {
    name: "copyrights",
    message: messages.copyrights,
    href: "/copyrights",
    icon: faCopyright,
    hotkey: "g c",
    userCreatable: true,
  },
  {
    name: "tags",
    message: messages.tags,
    href: "/tags",
    icon: faTag,
    hotkey: "g t",
    userCreatable: true,
  },
  {
    name: "galleries",
    message: messages.galleries,
    href: "/galleries",
    icon: faImages,
    hotkey: "g l",
    userCreatable: true,
  },
  {
    name: "groups",
    message: messages.groups,
    href: "/groups",
    icon: faFilm,
    hotkey: "g v",
    userCreatable: true,
  },
  {
    name: "markers",
    message: messages.markers,
    href: "/scenes/markers",
    icon: faMapMarkerAlt,
    hotkey: "g k",
  },
];

// Fork destinations share the native utility-button styling. Their labels
// show beside the icon on wide screens and inside the collapsed menu.
const utilityLinks: {
  to: string;
  icon: IconDefinition;
  label: MessageDescriptor;
  title?: MessageDescriptor;
  exact?: boolean;
}[] = [
  {
    to: "/following",
    icon: faRss,
    label: { id: "navbar_utility.following", defaultMessage: "Following" },
    exact: true,
  },
  {
    to: "/identities",
    icon: faLink,
    label: { id: "navbar_utility.identities", defaultMessage: "Identities" },
    title: {
      id: "navbar_utility.identities_title",
      defaultMessage:
        "Connect source names to Characters, Artists and Copyrights",
    },
  },
  {
    to: "/image-duplicates",
    icon: faClone,
    label: { id: "navbar_utility.duplicates", defaultMessage: "Duplicates" },
    title: {
      id: "navbar_utility.duplicates_title",
      defaultMessage: "Review similar images",
    },
    exact: true,
  },
  {
    to: "/booru",
    icon: faGlobe,
    label: { id: "booru_browser.nav", defaultMessage: "Booru" },
    title: { id: "booru_browser.title", defaultMessage: "Booru browser" },
    exact: true,
  },
];

const newPathsList = allMenuItems
  .filter((item) => item.userCreatable)
  .map((item) => item.href);

const MainNavbarMenuItems = PatchComponent(
  "MainNavBar.MenuItems",
  (props: React.PropsWithChildren<unknown>) => {
    return <Nav>{props.children}</Nav>;
  }
);

const MainNavbarUtilityItems = PatchComponent(
  "MainNavBar.UtilityItems",
  (props: React.PropsWithChildren<unknown>) => {
    return <>{props.children}</>;
  }
);

export const MainNavbar: React.FC = () => {
  const history = useHistory();
  const location = useLocation();
  const { configuration } = useConfigurationContext();
  const { openManual } = React.useContext(ManualStateContext);

  const [expanded, setExpanded] = useState(false);

  // Show all menu items by default, unless config says otherwise.
  const menuItems = useMemo(() => {
    let cfgMenuItems = configuration?.interface.menuItems;
    if (!cfgMenuItems) {
      return allMenuItems;
    }

    cfgMenuItems = cfgMenuItems.map((item) => {
      if (item === "movies") {
        return "groups";
      }
      return item;
    });

    const enabled = new Set(cfgMenuItems);
    return allMenuItems.filter((menuItem) => enabled.has(menuItem.name));
  }, [configuration]);

  // react-bootstrap typing bug
  const navbarRef = useRef<HTMLElement | null>(null);
  const intl = useIntl();

  const maybeCollapse = useCallback((event: Event) => {
    if (
      navbarRef.current &&
      event.target instanceof Node &&
      !navbarRef.current.contains(event.target)
    ) {
      setExpanded(false);
    }
  }, []);

  useEffect(() => {
    if (expanded) {
      document.addEventListener("click", maybeCollapse);
      document.addEventListener("touchstart", maybeCollapse);
    }
    return () => {
      document.removeEventListener("click", maybeCollapse);
      document.removeEventListener("touchstart", maybeCollapse);
    };
  }, [expanded, maybeCollapse]);

  const goto = useCallback(
    (page: string) => {
      history.push(page);
      if (document.activeElement instanceof HTMLElement) {
        document.activeElement.blur();
      }
    },
    [history]
  );

  const pathname = location.pathname.replace(/\/$/, "");
  let newPath = newPathsList.includes(pathname) ? `${pathname}/new` : null;
  if (newPath !== null) {
    const queryParam = new URLSearchParams(location.search).get("q");
    if (queryParam) {
      newPath += "?q=" + encodeURIComponent(queryParam);
    }
  }

  // set up hotkeys
  useEffect(() => {
    Mousetrap.bind("?", () => openManual());
    Mousetrap.bind("g z", () => goto("/settings"));

    menuItems.forEach((item) => {
      Mousetrap.bind(item.hotkey, () => goto(item.href));
    });

    if (newPath) {
      Mousetrap.bind("n", () => history.push(String(newPath)));
    }

    return () => {
      Mousetrap.unbind("?");
      Mousetrap.unbind("g z");
      menuItems.forEach((item) => {
        Mousetrap.unbind(item.hotkey);
      });

      if (newPath) {
        Mousetrap.unbind("n");
      }
    };
  });

  function maybeRenderLogout() {
    if (SessionUtils.isLoggedIn()) {
      return (
        <Button
          className="minimal logout-button d-flex align-items-center"
          href={`${baseURL}logout`}
          title={intl.formatMessage({ id: "actions.logout" })}
        >
          <Icon icon={faSignOutAlt} />
        </Button>
      );
    }
  }

  const handleDismiss = useCallback(() => setExpanded(false), []);
  const followingUnseen = useFollowingUnseen();
  const followingEnabled = useFollowingEnabled();
  // Undefined until the server answers: shown as on, its default.
  const trashEnabled = useTrashEnabled() !== false;

  // Icon-only, between Donate and Statistics. While the trash is off the
  // button is greyed out and goes nowhere; leftover items stay reachable
  // from Settings > Tasks > Trash.
  function renderTrashButton() {
    if (!trashEnabled) {
      return (
        <span className="nav-utility nav-trash">
          <Button
            className="minimal d-flex align-items-center h-100 disabled"
            aria-disabled="true"
            aria-label={intl.formatMessage({ id: "navbar_utility.trash" })}
            title={intl.formatMessage({
              id: "navbar_utility.trash_disabled_title",
            })}
          >
            <Icon icon={faTrashAlt} />
          </Button>
        </span>
      );
    }
    return (
      <NavLink
        className="nav-utility nav-trash"
        exact
        to="/trash"
        onClick={handleDismiss}
      >
        <Button
          className="minimal d-flex align-items-center h-100"
          aria-label={intl.formatMessage({ id: "navbar_utility.trash" })}
          title={intl.formatMessage({ id: "navbar_utility.trash_title" })}
        >
          <Icon icon={faTrashAlt} />
        </Button>
      </NavLink>
    );
  }

  function renderUtilityButtons() {
    return (
      <>
        {utilityLinks
          .filter(({ to }) => followingEnabled || to !== "/following")
          .map(({ to, icon, label, title, exact }) => (
            <NavLink
              key={to}
              className="nav-utility"
              exact={exact}
              to={to}
              onClick={handleDismiss}
            >
              <Button
                className="minimal d-flex align-items-center h-100"
                title={intl.formatMessage(title ?? label)}
              >
                <Icon icon={icon} />
                <span className="nav-utility-label ml-1">
                  {intl.formatMessage(label)}
                </span>
                {to === "/following" && followingUnseen > 0 && (
                  <Badge
                    pill
                    variant="primary"
                    className="ml-1"
                    aria-label={intl.formatMessage(
                      { id: "following_action.navbar_new" },
                      { count: followingUnseen }
                    )}
                  >
                    {followingUnseen > 99 ? "99+" : followingUnseen}
                  </Badge>
                )}
              </Button>
            </NavLink>
          ))}
        <Nav.Link
          className="nav-utility"
          href="https://opencollective.com/stashapp"
          target="_blank"
          onClick={handleDismiss}
        >
          <Button
            className="minimal donate"
            title={intl.formatMessage({ id: "donate" })}
          >
            <Icon icon={faHeart} />
            <span className="d-none d-sm-inline">
              {intl.formatMessage(messages.donate)}
            </span>
          </Button>
        </Nav.Link>
        {renderTrashButton()}
        <NavLink
          className="nav-utility"
          exact
          to="/stats"
          onClick={handleDismiss}
        >
          <Button
            className="minimal d-flex align-items-center h-100"
            title={intl.formatMessage({ id: "statistics" })}
          >
            <Icon icon={faChartColumn} />
          </Button>
        </NavLink>
        <NavLink
          className="nav-utility"
          exact
          to="/settings"
          onClick={handleDismiss}
        >
          <SettingsButton />
        </NavLink>
        <Button
          className="nav-utility minimal"
          onClick={() => openManual()}
          title={intl.formatMessage({ id: "help" })}
        >
          <Icon icon={faQuestionCircle} />
        </Button>
        {maybeRenderLogout()}
      </>
    );
  }

  return (
    <Navbar
      collapseOnSelect
      fixed="top"
      variant="dark"
      bg="dark"
      className="top-nav"
      expand="xl"
      expanded={expanded}
      onToggle={setExpanded}
      ref={navbarRef}
    >
      <Navbar.Collapse className="bg-dark order-sm-1">
        <MainNavbarMenuItems>
          {menuItems.map(({ href, icon, message }) => (
            <Nav.Link
              eventKey={href}
              as="div"
              key={href}
              className="col-4 col-sm-3 col-md-2 col-lg-auto"
            >
              <LinkContainer activeClassName="active" exact to={href}>
                <Button className="minimal p-4 px-xl-1 py-xl-2 d-flex d-xl-inline-block flex-column justify-content-between align-items-center">
                  <Icon
                    {...{ icon }}
                    className="nav-menu-icon d-block d-xl-inline mb-2 mb-xl-0"
                  />
                  <span>{intl.formatMessage(message)}</span>
                </Button>
              </LinkContainer>
            </Nav.Link>
          ))}
        </MainNavbarMenuItems>
        <Nav>
          <MainNavbarUtilityItems>
            {renderUtilityButtons()}
          </MainNavbarUtilityItems>
        </Nav>
      </Navbar.Collapse>

      <Navbar.Brand as="div" onClick={handleDismiss}>
        <Link to="/">
          <Button className="minimal brand-link d-inline-block">Stash</Button>
        </Link>
      </Navbar.Brand>

      <Nav className="navbar-buttons flex-row ml-auto order-xl-2">
        <GlobalMediaUpload />
        {!!newPath && (
          <div className="mr-2">
            <Link to={newPath}>
              <Button variant="primary" data-action="new">
                <FormattedMessage id="new" defaultMessage="New" />
              </Button>
            </Link>
          </div>
        )}
        <MainNavbarUtilityItems>
          {renderUtilityButtons()}
        </MainNavbarUtilityItems>
        <Navbar.Toggle className="nav-menu-toggle ml-sm-2">
          <Icon icon={expanded ? faTimes : faBars} />
        </Navbar.Toggle>
      </Nav>
    </Navbar>
  );
};
