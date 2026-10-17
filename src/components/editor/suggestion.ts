import { Extension, type Range, type Editor } from "@tiptap/core";
import Suggestion, { SuggestionOptions, SuggestionProps, SuggestionKeyDownProps } from "@tiptap/suggestion";
import { SLASH_COMMANDS, CommandItem } from "./SlashCommandMenu";

export interface SuggestionState {
  isOpen: boolean;
  query: string;
  range: Range;
  clientRect: (() => DOMRect | null) | null;
  items: CommandItem[];
  selectedIndex: number;
}

export interface SuggestionHandlers {
  onStateChange: (stateOrFn: SuggestionState | null | ((prev: SuggestionState | null) => SuggestionState | null)) => void;
  onKeyDownRef: React.MutableRefObject<((props: SuggestionKeyDownProps) => boolean) | null>;
}

export function createSlashSuggestionExtension(handlers: SuggestionHandlers) {
  let selectedIndex = 0;
  let currentItems: CommandItem[] = [];

  return Extension.create({
    name: "slash-command-suggestion",
    addProseMirrorPlugins() {
      const editor: Editor = this.editor;

      const suggestionOptions: Omit<SuggestionOptions<CommandItem>, "editor"> = {
        char: "/",
        startOfLine: false,
        items: ({ query }) => {
          const q = query.toLowerCase().trim();
          if (!q) return SLASH_COMMANDS;
          return SLASH_COMMANDS.filter(
            (item) => item.title.toLowerCase().includes(q) || item.description.toLowerCase().includes(q),
          );
        },
        render: () => {
          return {
            onStart: (props: SuggestionProps<CommandItem>) => {
              selectedIndex = 0;
              currentItems = props.items;
              handlers.onStateChange({
                isOpen: true,
                query: props.query,
                range: props.range,
                clientRect: props.clientRect ?? null,
                items: props.items,
                selectedIndex,
              });
            },
            onUpdate: (props: SuggestionProps<CommandItem>) => {
              currentItems = props.items;
              selectedIndex = Math.min(selectedIndex, Math.max(0, currentItems.length - 1));
              handlers.onStateChange({
                isOpen: true,
                query: props.query,
                range: props.range,
                clientRect: props.clientRect ?? null,
                items: props.items,
                selectedIndex,
              });
            },
            onKeyDown: (props: SuggestionKeyDownProps) => {
              if (props.event.key === "ArrowUp") {
                selectedIndex = (selectedIndex + currentItems.length - 1) % currentItems.length;
                handlers.onStateChange((prev) => (prev ? { ...prev, selectedIndex } : null));
                return true;
              }
              if (props.event.key === "ArrowDown") {
                selectedIndex = (selectedIndex + 1) % currentItems.length;
                handlers.onStateChange((prev) => (prev ? { ...prev, selectedIndex } : null));
                return true;
              }
              if (props.event.key === "Enter") {
                const item = currentItems[selectedIndex];
                if (item) {
                  item.command(editor, props.range);
                  handlers.onStateChange(null);
                  return true;
                }
              }
              if (props.event.key === "Escape") {
                handlers.onStateChange(null);
                return true;
              }
              return false;
            },
            onExit: () => {
              handlers.onStateChange(null);
            },
          };
        },
      };

      return [
        Suggestion({
          editor: this.editor,
          ...suggestionOptions,
        }),
      ];
    },
  });
}
