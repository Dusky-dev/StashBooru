import React from "react";
import { FormattedMessage, useIntl } from "react-intl";
import * as GQL from "src/core/generated-graphql";
import TextUtils from "src/utils/text";
import { DirectorLink } from "src/components/Shared/Link";
import { CustomFields } from "src/components/Shared/CustomFields";
import { BooruTagSidebar } from "src/components/Shared/BooruTagSidebar";
import { SceneFileInfoPanel } from "./SceneFileInfoPanel";
import { Icon } from "src/components/Shared/Icon";
import { faLock } from "@fortawesome/free-solid-svg-icons";
import { sceneLockableFields } from "src/components/Scenes/lockableFields";

interface ISceneDetailProps {
  scene: NonNullable<GQL.FindSceneQuery["findScene"]>;
}

export const SceneDetailPanel: React.FC<ISceneDetailProps> = (props) => {
  const intl = useIntl();

  function renderDetails() {
    if (!props.scene.details || props.scene.details === "") return;
    return (
      <>
        <h6>
          <FormattedMessage id="details" />:{" "}
        </h6>
        <p className="pre">{props.scene.details}</p>
      </>
    );
  }

  function renderLockedFields() {
    if (props.scene.locked_fields.length === 0) return;
    const names = props.scene.locked_fields.map((f) =>
      intl.formatMessage({ id: sceneLockableFields[f].messageID })
    );
    return (
      <h6 className="scene-locked-fields">
        <Icon icon={faLock} /> <FormattedMessage id="locked" />:{" "}
        {intl.formatList(names)}
      </h6>
    );
  }

  // filename should use entire row if there is no studio
  const sceneDetailsWidth = props.scene.studio ? "col-9" : "col-12";

  return (
    <>
      <BooruTagSidebar
        tags={props.scene.effective_associations.tags}
        artists={props.scene.effective_associations.artists}
        characters={props.scene.effective_associations.performers}
        copyrights={props.scene.effective_associations.copyrights}
        provenance={props.scene.effective_associations.provenance}
      />
      <div className="row">
        <div className={`${sceneDetailsWidth} col-12 scene-details`}>
          <h6>
            <FormattedMessage id="created_at" />:{" "}
            {TextUtils.formatDateTime(intl, props.scene.created_at)}{" "}
          </h6>
          <h6>
            <FormattedMessage id="updated_at" />:{" "}
            {TextUtils.formatDateTime(intl, props.scene.updated_at)}{" "}
          </h6>
          {props.scene.production_date && (
            <h6>
              <FormattedMessage id="production_date" />:{" "}
              {TextUtils.formatFuzzyDate(intl, props.scene.production_date)}
            </h6>
          )}
          {props.scene.code && (
            <h6>
              <FormattedMessage id="scene_code" />: {props.scene.code}{" "}
            </h6>
          )}
          {props.scene.director && (
            <h6>
              <FormattedMessage id="director" />:{" "}
              <DirectorLink director={props.scene.director} linkType="scene" />
            </h6>
          )}
          {renderLockedFields()}
        </div>
      </div>
      <div className="row">
        <div className="col-12">
          {renderDetails()}
          <CustomFields values={props.scene.custom_fields} fullWidth />
          <hr />
          <h6>File info</h6>
          <SceneFileInfoPanel scene={props.scene} />
        </div>
      </div>
    </>
  );
};

export default SceneDetailPanel;
