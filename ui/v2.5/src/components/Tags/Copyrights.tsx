import { ProfileMergeButton } from "src/components/Shared/ProfileMergeModal";
import { IdentitySources } from "src/components/Identities/identity";
import React, { useEffect, useMemo, useRef, useState } from "react";
import { FormattedMessage } from "react-intl";
import { Helmet } from "react-helmet-async";
import { Col, Form, Row, Spinner, Tab, Tabs } from "react-bootstrap";
import {
  Route,
  Switch,
  useHistory,
  useLocation,
  useParams,
} from "react-router-dom";
import cx from "classnames";

import * as GQL from "src/core/generated-graphql";
import {
  useCopyrightCreate,
  useCopyrightUpdate,
  useCopyrightDestroy,
  useCopyrightPerformersUpdate,
} from "src/core/StashService";
import { useCopyrightFilterHook } from "src/core/copyrights";
import {
  Copyright,
  CopyrightSelect,
} from "src/components/Copyrights/CopyrightSelect";
import { CopyrightGrid } from "src/components/Copyrights/CopyrightGrid";
import {
  CopyrightBreadcrumb,
  CopyrightChildrenOrderControl,
} from "src/components/Copyrights/CopyrightTaxonomyControls";
import { DetailsEditNavbar } from "src/components/Shared/DetailsEditNavbar";
import { DetailImage } from "src/components/Shared/DetailImage";
import { DetailItem } from "src/components/Shared/DetailItem";
import { FavoriteIcon } from "src/components/Shared/FavoriteIcon";
import { BackgroundImage } from "src/components/Shared/DetailsPage/BackgroundImage";
import { AliasList } from "src/components/Shared/DetailsPage/AliasList";
import { DetailTitle } from "src/components/Shared/DetailsPage/DetailTitle";
import { HeaderImage } from "src/components/Shared/DetailsPage/HeaderImage";
import {
  TabTitleCounter,
  useTabKey,
} from "src/components/Shared/DetailsPage/Tabs";
import {
  FollowedPosts,
  useFollowedUnseen,
} from "src/components/Following/FollowedPosts";
import { useFollowingEnabled } from "src/components/Following/enabled";
import { ExpandCollapseButton } from "src/components/Shared/CollapseButton";
import {
  Performer,
  PerformerSelect,
} from "src/components/Performers/PerformerSelect";
import { FilteredPerformerList } from "src/components/Performers/PerformerList";
import { FilteredSceneList } from "src/components/Scenes/SceneList";
import { FilteredImageList } from "src/components/Images/ImageList";
import { FilteredMediaList } from "src/components/Media/MediaList";
import { View } from "src/components/List/views";
import { useConfigurationContext } from "src/hooks/Config";
import { useToast } from "src/hooks/Toast";
import ImageUtils from "src/utils/image";
import { errorToString } from "src/utils";

interface CopyrightFormValues {
  name: string;
  sort_name: string;
  description: string;
  ignored: boolean;
  aliases: string;
  parents: Copyright[];
  children: Copyright[];
}

const noParents: Copyright[] = [];
const emptyValues: CopyrightFormValues = {
  name: "",
  sort_name: "",
  description: "",
  ignored: false,
  aliases: "",
  parents: [],
  children: [],
};

function aliasesFromText(value: string) {
  return value
    .split(/[,\n]/)
    .map((item) => item.trim())
    .filter(Boolean);
}

export const CopyrightDetailsPanel: React.FC<{
  copyright: GQL.CopyrightDataFragment;
  fullWidth?: boolean;
}> = ({ copyright, fullWidth }) => {
  const hasMain = copyright.parents.length > 0;
  const hasSub = copyright.ordered_children.length > 0;

  return (
    <>
      <div className="detail-group">
        <CopyrightBreadcrumb items={copyright.breadcrumb} />
        {copyright.description ? (
          <DetailItem
            id="details"
            value={copyright.description}
            fullWidth={fullWidth}
          />
        ) : null}
        <IdentitySources
          kind="copyright"
          entityID={copyright.id}
          entityName={copyright.name}
        />
      </div>
      {/* Main Copyrights first, Sub-Copyrights below; no tabs to switch. */}
      {hasMain ? (
        <section className="copyright-hierarchy-group mt-3">
          <h3 className="copyright-hierarchy-heading">
            <FormattedMessage
              id="copyright_hierarchy.main_heading"
              values={{ count: copyright.parents.length }}
            />
          </h3>
          <CopyrightGrid items={copyright.parents} label="Main Copyrights" />
        </section>
      ) : null}
      {hasSub ? (
        <section className="copyright-hierarchy-group mt-3">
          <h3 className="copyright-hierarchy-heading">
            <FormattedMessage
              id="copyright_hierarchy.sub_heading"
              values={{ count: copyright.ordered_children.length }}
            />
          </h3>
          <CopyrightGrid
            items={copyright.ordered_children}
            label="Sub-Copyrights"
          />
          <CopyrightChildrenOrderControl
            parentID={copyright.id}
            orderedChildren={copyright.ordered_children}
          />
        </section>
      ) : null}
    </>
  );
};

const CopyrightEditPanel: React.FC<{
  copyright?: GQL.CopyrightDataFragment;
  create?: boolean;
  initialParents?: Copyright[];
  onSaved: (copyright: GQL.CopyrightDataFragment) => void;
  onCancel: () => void;
  setImage: (image?: string | null) => void;
  setEncodingImage: (loading: boolean) => void;
}> = ({
  copyright,
  create = false,
  initialParents = noParents,
  onSaved,
  onCancel,
  setImage,
  setEncodingImage,
}) => {
  const history = useHistory();
  const Toast = useToast();
  const [createCopyright] = useCopyrightCreate();
  const [updateCopyright] = useCopyrightUpdate();
  const [destroyCopyright] = useCopyrightDestroy();
  const [updatePerformers] = useCopyrightPerformersUpdate();
  // Each keyed editor owns its draft. Mutation/refetch cache writes for the same
  // Copyright or its initial parent must not replace a rejected save's values.
  const [values, setValues] = useState<CopyrightFormValues>(() =>
    copyright
      ? {
          name: copyright.name,
          sort_name: copyright.sort_name,
          description: copyright.description,
          ignored: copyright.ignored,
          aliases: copyright.aliases.join("\n"),
          parents: copyright.parents,
          children: copyright.ordered_children,
        }
      : { ...emptyValues, parents: initialParents }
  );
  const [performers, setPerformers] = useState<Performer[]>(
    () => copyright?.performers ?? []
  );
  // Metadata and Character links are separate native mutations. Once creation
  // succeeds, a link failure must retry an update of that ID, not create again.
  const savedID = useRef(copyright?.id);
  const [imageValue, setImageValue] = useState<string | null>();
  const [imageTouched, setImageTouched] = useState(false);
  const [saving, setSaving] = useState(false);

  const encodingImage = ImageUtils.usePasteImage((data) => {
    setImageValue(data);
    setImage(data);
    setImageTouched(true);
  });

  useEffect(() => {
    setEncodingImage(encodingImage);
  }, [encodingImage, setEncodingImage]);

  function setEditedImage(data: string | null) {
    setImageValue(data);
    setImage(data);
    setImageTouched(true);
  }

  function onImageChange(event: React.FormEvent<HTMLInputElement>) {
    ImageUtils.onImageChange(event, setEditedImage);
  }

  async function save() {
    const name = values.name.trim();
    if (saving || !name) return;

    setSaving(true);
    try {
      const input = {
        name,
        sort_name: values.sort_name.trim(),
        description: values.description,
        ignored: values.ignored,
        aliases: aliasesFromText(values.aliases),
        parent_ids: values.parents.map((item) => item.id),
        child_ids: values.children.map((item) => item.id),
        ...(imageTouched ? { image: imageValue } : {}),
      };

      let saved: GQL.CopyrightDataFragment | undefined;
      if (!savedID.current) {
        const result = await createCopyright({
          variables: { input },
          refetchQueries: ["FindCopyrights"],
          awaitRefetchQueries: true,
        });
        saved = result.data?.copyrightCreate;
      } else {
        const result = await updateCopyright({
          variables: { input: { id: savedID.current, ...input } },
        });
        saved = result.data?.copyrightUpdate;
      }

      if (!saved) return;
      savedID.current = saved.id;

      await updatePerformers({
        variables: {
          copyrightID: saved.id,
          performerIDs: performers.map((item) => item.id),
        },
      }).catch((error) => {
        throw new Error(
          `Copyright details were saved, but Character links could not be saved. Correct the selection and retry. ${errorToString(error)}`
        );
      });

      Toast.success(`Saved Copyright “${saved.name}”.`);
      onSaved(saved);
    } catch (error) {
      Toast.error(error);
    } finally {
      setSaving(false);
    }
  }

  async function destroy() {
    if (!copyright) return;
    setSaving(true);
    try {
      await destroyCopyright({ variables: { id: copyright.id } });
      history.replace("/copyrights");
    } catch (error) {
      Toast.error(error);
      setSaving(false);
    }
  }

  const field = (label: React.ReactNode, control: React.ReactNode) => (
    <Form.Group as={Row}>
      <Form.Label column sm={3} xl={2}>
        {label}
      </Form.Label>
      <Col sm={9} xl={7}>
        {control}
      </Col>
    </Form.Group>
  );

  return (
    <>
      {create ? <h2>New Copyright</h2> : null}
      <Form
        noValidate
        onSubmit={(event) => event.preventDefault()}
        id="copyright-edit"
      >
        {field(
          "Name",
          <Form.Control
            className="text-input"
            value={values.name}
            onChange={(event) =>
              setValues({ ...values, name: event.currentTarget.value })
            }
          />
        )}
        {field(
          <FormattedMessage
            id="copyright_hierarchy.sort_name_label"
            defaultMessage="Sort alphabetically as (optional)"
          />,
          <>
            <Form.Control
              className="text-input"
              value={values.sort_name}
              onChange={(event) =>
                setValues({ ...values, sort_name: event.currentTarget.value })
              }
            />
            <Form.Text className="text-muted">
              <FormattedMessage id="copyright_hierarchy.sort_name_help" />
            </Form.Text>
          </>
        )}
        {field(
          "Aliases",
          <Form.Control
            className="text-input"
            as="textarea"
            rows={3}
            value={values.aliases}
            onChange={(event) =>
              setValues({ ...values, aliases: event.currentTarget.value })
            }
            placeholder="One alias per line"
          />
        )}
        {field(
          "Details",
          <Form.Control
            className="text-input"
            as="textarea"
            rows={5}
            value={values.description}
            onChange={(event) =>
              setValues({ ...values, description: event.currentTarget.value })
            }
          />
        )}
        <Form.Check
          className="mb-3"
          type="checkbox"
          id="copyright-ignored"
          checked={values.ignored}
          onChange={(event) =>
            setValues({ ...values, ignored: event.currentTarget.checked })
          }
          label={<FormattedMessage id="ignored" />}
        />
        {field(
          "Main Copyrights",
          <>
            <CopyrightSelect
              isMulti
              values={values.parents}
              excludeIds={copyright ? [copyright.id] : []}
              onSelect={(parents) => setValues({ ...values, parents })}
              noSelectionString="Select Main Copyrights"
              creatable={false}
            />
            <Form.Text className="text-muted">
              <FormattedMessage id="copyright_hierarchy.parent_help" />
            </Form.Text>
          </>
        )}
        {field(
          "Sub-Copyrights",
          <CopyrightSelect
            isMulti
            values={values.children}
            excludeIds={copyright ? [copyright.id] : []}
            onSelect={(children) => setValues({ ...values, children })}
            noSelectionString="Select Sub-Copyrights"
            creatable={false}
          />
        )}
      </Form>

      <Tabs
        defaultActiveKey="characters"
        id="copyright-edit-tabs"
        className="mt-3"
      >
        <Tab eventKey="characters" title={`Characters (${performers.length})`}>
          <div className="pt-3">
            <PerformerSelect
              isMulti
              values={performers}
              onSelect={setPerformers}
              noSelectionString="Select Characters"
            />
          </div>
        </Tab>
      </Tabs>

      <DetailsEditNavbar
        objectName={values.name || "Copyright"}
        classNames="col-xl-9 mt-3"
        isNew={create}
        isEditing
        onToggleEdit={onCancel}
        onSave={save}
        saveDisabled={saving || !values.name.trim()}
        onImageChange={onImageChange}
        onImageChangeURL={setEditedImage}
        onClearImage={() => setEditedImage(null)}
        onDelete={destroy}
        acceptSVG
      />
    </>
  );
};

const CopyrightMediaTabs: React.FC<{
  copyright: GQL.CopyrightDataFragment;
  initialTab?: string;
  abbreviateCounter: boolean;
}> = ({ copyright, initialTab, abbreviateCounter }) => {
  const populatedDefaultTab =
    copyright.subtree_image_count > 0
      ? "images"
      : copyright.subtree_scene_count > 0
        ? "videos"
        : "characters";
  const followingEnabled = useFollowingEnabled();
  const { activeTabKey, setTabKey } = useTabKey({
    tabKey: initialTab,
    validTabs: [
      "all",
      "images",
      "videos",
      "characters",
      ...(followingEnabled ? ["followed"] : []),
    ],
    defaultTabKey: populatedDefaultTab,
    baseURL: `/copyrights/${copyright.id}`,
  });

  const imageFilterHook = useCopyrightFilterHook(copyright);
  const followedUnseen = useFollowedUnseen("copyright", copyright.id);

  const renderImages = () => (
    <FilteredImageList
      filterHook={imageFilterHook}
      alterQuery
      view={View.CopyrightImages}
    />
  );

  const renderVideos = () => (
    <FilteredSceneList
      filterHook={imageFilterHook}
      alterQuery
      view={View.CopyrightScenes}
    />
  );

  return (
    <Tabs
      id="copyright-media-tabs"
      activeKey={activeTabKey}
      onSelect={setTabKey}
      mountOnEnter
      unmountOnExit
    >
      <Tab
        eventKey="all"
        title={
          <TabTitleCounter
            messageID="media_all"
            count={
              copyright.subtree_image_count + copyright.subtree_scene_count
            }
            abbreviateCounter={abbreviateCounter}
          />
        }
      >
        <FilteredMediaList
          key={copyright.id}
          filterHook={imageFilterHook}
          view={View.CopyrightMedia}
        />
      </Tab>
      <Tab
        eventKey="images"
        title={
          <TabTitleCounter
            messageID="images"
            count={copyright.subtree_image_count}
            abbreviateCounter={abbreviateCounter}
          />
        }
      >
        {renderImages()}
      </Tab>
      <Tab
        eventKey="videos"
        title={
          <TabTitleCounter
            messageID="scenes"
            count={copyright.subtree_scene_count}
            abbreviateCounter={abbreviateCounter}
          />
        }
      >
        {renderVideos()}
      </Tab>
      <Tab
        eventKey="characters"
        title={
          <TabTitleCounter
            messageID="performers"
            count={copyright.subtree_performer_count}
            abbreviateCounter={abbreviateCounter}
          />
        }
      >
        <FilteredPerformerList
          filterHook={imageFilterHook}
          alterQuery
          view={View.CopyrightPerformers}
        />
      </Tab>
      {followingEnabled && (
        <Tab
          eventKey="followed"
          title={
            <TabTitleCounter
              messageID="following_action.followed.tab"
              count={followedUnseen}
              abbreviateCounter={abbreviateCounter}
            />
          }
        >
          <FollowedPosts kind="copyright" entityID={copyright.id} />
        </Tab>
      )}
    </Tabs>
  );
};

const CopyrightDetail: React.FC = () => {
  const { id, tab } = useParams<{ id: string; tab?: string }>();
  const history = useHistory();
  const Toast = useToast();
  const { configuration } = useConfigurationContext();
  const uiConfig = configuration?.ui;
  const abbreviateCounter = uiConfig?.abbreviateCounters ?? false;
  const enableBackgroundImage = uiConfig?.enableTagBackgroundImage ?? false;
  const showAllDetails = uiConfig?.showAllDetails ?? true;
  const compactExpandedDetails = uiConfig?.compactExpandedDetails ?? false;
  const [collapsed, setCollapsed] = useState(!showAllDetails);
  const [editing, setEditing] = useState(false);
  const [image, setImage] = useState<string | null>();
  const [encodingImage, setEncodingImage] = useState(false);
  const [autoTagRunning, setAutoTagRunning] = useState(false);
  const [updateCopyright] = useCopyrightUpdate();
  const [destroyCopyright] = useCopyrightDestroy();
  const { data, loading, refetch } = GQL.useFindCopyrightQuery({
    variables: { id },
  });

  const copyright = data?.findCopyright;

  const activeImage = useMemo(() => {
    if (!copyright) return undefined;
    if (editing) {
      if (image === null) return undefined;
      if (image) return image;
    }
    return copyright.image_path;
  }, [copyright, editing, image]);

  if (loading) return <Spinner animation="border" />;
  if (!copyright) {
    return <div className="alert alert-warning">Copyright not found.</div>;
  }
  const copyrightID = copyright.id;

  async function setFavorite(value: boolean) {
    await updateCopyright({
      variables: { input: { id: copyrightID, favorite: value } },
    });
    void refetch();
  }

  async function destroy() {
    try {
      await destroyCopyright({ variables: { id: copyrightID } });
      history.replace("/copyrights");
    } catch (error) {
      Toast.error(error);
    }
  }

  async function onAutoTag() {
    if (autoTagRunning) return;

    setAutoTagRunning(true);
    try {
      const response = await fetch(`/tag/copyright/${copyrightID}/auto-tag`, {
        method: "POST",
      });
      if (!response.ok) {
        throw new Error((await response.text()) || response.statusText);
      }
      await refetch();
      Toast.success("Copyright auto-tag completed");
    } catch (error) {
      Toast.error(error);
    } finally {
      setAutoTagRunning(false);
    }
  }

  function finishEdit() {
    setEditing(false);
    setImage(undefined);
    void refetch();
  }

  const headerClassName = cx("detail-header", {
    edit: editing,
    collapsed,
    "full-width": !collapsed && !compactExpandedDetails,
  });

  return (
    <div id="tag-page" className="row">
      <Helmet title={copyright.name} />
      <div className={headerClassName}>
        <BackgroundImage
          imagePath={copyright.image_path ?? undefined}
          show={enableBackgroundImage && !editing && !!copyright.image_path}
        />
        <div className="detail-container">
          <HeaderImage encodingImage={encodingImage}>
            {activeImage ? (
              <DetailImage
                className="logo"
                alt={copyright.name}
                src={activeImage}
              />
            ) : null}
          </HeaderImage>
          <div className="row">
            <div className="tag-head col">
              <DetailTitle name={copyright.name} classNamePrefix="tag">
                {!editing ? (
                  <ExpandCollapseButton
                    collapsed={collapsed}
                    setCollapsed={(value) => setCollapsed(value)}
                  />
                ) : null}
                <span className="name-icons">
                  <FavoriteIcon
                    favorite={copyright.favorite}
                    onToggleFavorite={setFavorite}
                  />
                </span>
              </DetailTitle>
              <AliasList aliases={copyright.aliases} />
              {editing ? (
                <CopyrightEditPanel
                  key={copyright.id}
                  copyright={copyright}
                  onSaved={finishEdit}
                  onCancel={() => {
                    setEditing(false);
                    setImage(undefined);
                  }}
                  setImage={setImage}
                  setEncodingImage={setEncodingImage}
                />
              ) : (
                <>
                  <CopyrightDetailsPanel
                    copyright={copyright}
                    fullWidth={!collapsed && !compactExpandedDetails}
                  />
                  <DetailsEditNavbar
                    objectName={copyright.name}
                    isNew={false}
                    isEditing={false}
                    onToggleEdit={() => setEditing(true)}
                    onSave={() => {}}
                    onImageChange={() => {}}
                    onClearImage={() => {}}
                    onAutoTag={onAutoTag}
                    autoTagDisabled={autoTagRunning}
                    onDelete={destroy}
                    classNames="mb-2"
                    customButtons={
                      <ProfileMergeButton
                        kind="copyright"
                        current={{ id: copyright.id, name: copyright.name }}
                        onMerged={(id) => history.replace(`/copyrights/${id}`)}
                      />
                    }
                  />
                </>
              )}
            </div>
          </div>
        </div>
      </div>

      <div className="detail-body">
        <div className="tag-body">
          <div className="tag-tabs">
            {!editing ? (
              <CopyrightMediaTabs
                copyright={copyright}
                initialTab={tab}
                abbreviateCounter={abbreviateCounter}
              />
            ) : null}
          </div>
        </div>
      </div>
    </div>
  );
};

const CopyrightCreate: React.FC = () => {
  const history = useHistory();
  const location = useLocation();
  const [image, setImage] = useState<string | null>();
  const [encodingImage, setEncodingImage] = useState(false);
  const parentID = new URLSearchParams(location.search).get("parent_id");
  const { data, loading } = GQL.useFindCopyrightQuery({
    variables: { id: parentID ?? "" },
    skip: !parentID,
  });
  const parent = data?.findCopyright;
  const initialParents = useMemo(() => (parent ? [parent] : []), [parent]);

  if (loading) return <Spinner animation="border" />;
  if (parentID && !parent) {
    return <div className="alert alert-warning">Main Copyright not found.</div>;
  }

  return (
    <div className="row new-view" id="tag-page">
      <div className="tag-details col-md-8">
        <div className="text-center logo-container">
          {encodingImage ? (
            <Spinner animation="border" />
          ) : image ? (
            <img className="logo" alt="" src={image} />
          ) : null}
        </div>
        <CopyrightEditPanel
          key={`new:${parentID ?? ""}`}
          create
          initialParents={initialParents}
          onSaved={(created) => history.replace(`/copyrights/${created.id}`)}
          onCancel={() => history.push("/copyrights")}
          setImage={setImage}
          setEncodingImage={setEncodingImage}
        />
      </div>
    </div>
  );
};

const CopyrightRoutes: React.FC = () => (
  <>
    <Helmet title="Copyrights" />
    <Switch>
      <Route exact path="/copyrights/new" component={CopyrightCreate} />
      <Route path="/copyrights/:id/:tab?" component={CopyrightDetail} />
    </Switch>
  </>
);

export default CopyrightRoutes;
