import React, { useState } from "react";
import { defineMessages, useIntl } from "react-intl";
import { LoadingIndicator } from "src/components/Shared/LoadingIndicator";
import { CharacterDedupTask } from "./CharacterDedupTask";
import { MediaDatesTask } from "./MediaDatesTask";
import { LibraryTasks } from "./LibraryTasks";
import { DataManagementTasks } from "./DataManagementTasks";
import { MediaBackupTask } from "./MediaBackupTask";
import { PluginTasks } from "./PluginTasks";
import { JobTable } from "./JobTable";
import { SettingsDisclosure } from "../SettingsDisclosure";
import { SettingsTools } from "../SettingsToolsPanel";
import { SettingSection } from "../SettingSection";
import { TrashSettings } from "../TrashSettings";

const sections = defineMessages({
  library: {
    id: "config.tasks.sections.library",
    defaultMessage: "Update library",
  },
  library_help: {
    id: "config.tasks.sections.library_help",
    defaultMessage:
      "Scan folders, inspect animated images, generate previews and hashes, or match metadata from paths.",
  },
  profiles: {
    id: "config.tasks.sections.profiles",
    defaultMessage: "Review Characters",
  },
  profiles_help: {
    id: "config.tasks.sections.profiles_help",
    defaultMessage: "Preview duplicate Character merges before applying them.",
  },
  maintenance: {
    id: "config.tasks.sections.maintenance",
    defaultMessage: "Backup & maintenance",
  },
  maintenance_help: {
    id: "config.tasks.sections.maintenance_help",
    defaultMessage:
      "Back up the database, import or export metadata, clean generated files and run migrations.",
  },
  tools: {
    id: "config.tasks.sections.tools",
    defaultMessage: "Tools",
  },
  tools_help: {
    id: "config.tasks.sections.tools_help",
    defaultMessage:
      "Check metadata health, find duplicate Videos or open developer tools.",
  },
  plugins: {
    id: "config.tasks.sections.plugins",
    defaultMessage: "Plugin tasks",
  },
  plugins_help: {
    id: "config.tasks.sections.plugins_help",
    defaultMessage: "Tasks from enabled plugins appear here when available.",
  },
});

export const SettingsTasksPanel: React.FC = () => {
  const intl = useIntl();
  const [isAnonymiseRunning, setIsAnonymiseRunning] = useState<boolean>(false);

  if (isAnonymiseRunning) {
    return (
      <LoadingIndicator
        message={intl.formatMessage({
          id: "config.tasks.anonymising_database",
        })}
      />
    );
  }

  return (
    <div id="tasks-panel">
      <div className="tasks-panel-queue" id="job-queue">
        <h1>{intl.formatMessage({ id: "config.tasks.job_queue" })}</h1>
        <JobTable />
      </div>

      <div className="tasks-panel-tasks">
        <SettingsDisclosure
          id="tasks-library"
          remember
          title={intl.formatMessage(sections.library)}
          description={intl.formatMessage(sections.library_help)}
        >
          <LibraryTasks />
          <hr />
          <MediaDatesTask />
        </SettingsDisclosure>
        <SettingsDisclosure
          id="tasks-profiles"
          remember
          title={intl.formatMessage(sections.profiles)}
          description={intl.formatMessage(sections.profiles_help)}
        >
          <CharacterDedupTask />
        </SettingsDisclosure>
        <SettingsDisclosure
          id="tasks-maintenance"
          remember
          title={intl.formatMessage(sections.maintenance)}
          description={intl.formatMessage(sections.maintenance_help)}
        >
          <MediaBackupTask />
          <hr />
          <DataManagementTasks setIsAnonymiseRunning={setIsAnonymiseRunning} />
          <hr />
          <SettingSection headingID="config.trash.heading" id="trash">
            <TrashSettings />
          </SettingSection>
        </SettingsDisclosure>
        <SettingsDisclosure
          id="tasks-tools"
          remember
          title={intl.formatMessage(sections.tools)}
          description={intl.formatMessage(sections.tools_help)}
        >
          <SettingsTools />
        </SettingsDisclosure>
        <SettingsDisclosure
          id="tasks-plugins"
          remember
          title={intl.formatMessage(sections.plugins)}
          description={intl.formatMessage(sections.plugins_help)}
        >
          <PluginTasks />
        </SettingsDisclosure>
      </div>
    </div>
  );
};
