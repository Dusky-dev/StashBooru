import React, { useEffect, useRef, useState } from "react";
import { Button } from "react-bootstrap";
import { FormattedMessage, useIntl } from "react-intl";
import { faUndo } from "@fortawesome/free-solid-svg-icons";
import * as GQL from "src/core/generated-graphql";
import {
  mutateRestoreMaintenanceBackup,
  useJobsSubscribe,
} from "src/core/StashService";
import { ModalComponent } from "src/components/Shared/Modal";
import { useConfigurationContext } from "src/hooks/Config";
import { useToast } from "src/hooks/Toast";
import { BooleanSetting, Setting } from "../Inputs";
import { useSettings } from "../context";

type MaintenanceBackup =
  GQL.MaintenanceBackupsQuery["maintenanceBackups"][number];

const messages = "config.tasks.maintenance_backups";

/** Says in a confirmation whether the removed entries are saved first. */
export const MaintenanceBackupNotice: React.FC = () => {
  const { configuration } = useConfigurationContext();
  return (
    <FormattedMessage
      id={`${messages}.${
        configuration.general.backupBeforeMaintenance
          ? "dialog_on"
          : "dialog_off"
      }`}
    />
  );
};

const BackupDetails: React.FC<{ backup: MaintenanceBackup }> = ({ backup }) => {
  const intl = useIntl();
  const { check, restored } = backup;
  const date = (value: string) =>
    intl.formatDate(value, { dateStyle: "medium", timeStyle: "short" });

  const entries = backup.images + backup.scenes + backup.galleries;

  return (
    <>
      <div>
        {entries > 0 || backup.files === 0 ? (
          <FormattedMessage
            id={`${messages}.counts`}
            values={{
              images: backup.images,
              videos: backup.scenes,
              galleries: backup.galleries,
            }}
          />
        ) : (
          <FormattedMessage
            id={`${messages}.counts_files`}
            values={{ files: backup.files }}
          />
        )}
      </div>
      <div>
        {backup.fullBackup ? (
          <FormattedMessage
            id={`${messages}.previous_full_backup`}
            values={{ backup: <code>{backup.fullBackup}</code> }}
          />
        ) : (
          <FormattedMessage id={`${messages}.no_full_backup`} />
        )}
      </div>
      {check && (
        <div className={check.error ? "text-warning" : undefined}>
          <FormattedMessage
            id={`${messages}.${check.error ? "check_failed" : "check_ok"}`}
            values={{
              backup: <code>{check.fullBackup}</code>,
              date: date(check.checkedAt),
              error: check.error,
            }}
          />
        </div>
      )}
      {restored && (
        <div>
          <FormattedMessage
            id={`${messages}.restored`}
            values={{
              date: date(restored.restoredAt),
              restored: restored.restored,
              present: restored.present,
              replaced: restored.replaced,
            }}
          />
        </div>
      )}
    </>
  );
};

export const MaintenanceBackups: React.FC<{ isBackupRunning: boolean }> = ({
  isBackupRunning,
}) => {
  const intl = useIntl();
  const Toast = useToast();
  const { general, saveGeneral } = useSettings();
  const [selected, setSelected] = useState<MaintenanceBackup>();
  const { data, error, refetch } = GQL.useMaintenanceBackupsQuery({
    fetchPolicy: "network-only",
  });

  // maintenance and restore jobs change the list when they end
  const jobsSubscribe = useJobsSubscribe();
  const jobEvent = jobsSubscribe.data?.jobsSubscribe;
  useEffect(() => {
    if (jobEvent?.type === GQL.JobStatusUpdateType.Remove) refetch();
  }, [jobEvent, refetch]);

  // and a new full backup checks it
  const wasBackupRunning = useRef(isBackupRunning);
  useEffect(() => {
    if (wasBackupRunning.current && !isBackupRunning) refetch();
    wasBackupRunning.current = isBackupRunning;
  }, [isBackupRunning, refetch]);

  const backups = data?.maintenanceBackups ?? [];
  const date = (backup: MaintenanceBackup) =>
    intl.formatDate(backup.createdAt, {
      dateStyle: "medium",
      timeStyle: "short",
    });

  async function onRestore(backup: MaintenanceBackup) {
    setSelected(undefined);
    try {
      await mutateRestoreMaintenanceBackup(backup.id);
      Toast.success(
        intl.formatMessage(
          { id: "config.tasks.added_job_to_queue" },
          { operation_name: intl.formatMessage({ id: `${messages}.restore` }) }
        )
      );
    } catch (e) {
      Toast.error(e);
    }
  }

  return (
    <>
      {selected && (
        <ModalComponent
          show
          icon={faUndo}
          header={intl.formatMessage({ id: `${messages}.heading` })}
          accept={{
            text: intl.formatMessage({ id: `${messages}.restore` }),
            onClick: () => onRestore(selected),
          }}
          cancel={{ onClick: () => setSelected(undefined) }}
        >
          <p>
            <FormattedMessage
              id={`${messages}.restore_confirm`}
              values={{ date: date(selected) }}
            />
          </p>
        </ModalComponent>
      )}
      <BooleanSetting
        id="backup-before-maintenance"
        checked={general.backupBeforeMaintenance ?? true}
        headingID={`${messages}.enabled`}
        subHeadingID={`${messages}.enabled_desc`}
        onChange={(v) => saveGeneral({ backupBeforeMaintenance: v })}
      />
      <div className="setting-group" id="maintenance-backups">
        <Setting
          headingID={`${messages}.heading`}
          subHeading={
            <>
              <FormattedMessage id={`${messages}.heading_desc`} />
              {error ? (
                <div className="text-danger">{error.message}</div>
              ) : (
                data &&
                backups.length === 0 && (
                  <div>
                    <FormattedMessage id={`${messages}.empty`} />
                  </div>
                )
              )}
            </>
          }
        />
        {backups.map((backup) => (
          <Setting
            key={backup.id}
            heading={
              <>
                {date(backup)} ·{" "}
                <FormattedMessage id={`${messages}.task_${backup.task}`} />
              </>
            }
            subHeading={<BackupDetails backup={backup} />}
          >
            <Button variant="secondary" onClick={() => setSelected(backup)}>
              <FormattedMessage id={`${messages}.restore`} />…
            </Button>
          </Setting>
        ))}
      </div>
    </>
  );
};
