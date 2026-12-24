import SwiftUI

/// Save all of Docker and go back to it later, like an undo for containers, images and volumes.
struct SnapshotsPage: View {
    @Environment(Engine.self) private var engine
    @State private var name = ""
    @State private var restoring: Snapshot?

    var body: some View {
        VStack(spacing: 0) {
            HStack(spacing: 10) {
                TextField("Name, optional, e.g. before the migration", text: $name)
                    .textFieldStyle(.plain)
                    .font(.system(size: 13))
                    .padding(.horizontal, 10).padding(.vertical, 6)
                    .background(Theme.surface, in: RoundedRectangle(cornerRadius: 8))
                    .overlay(RoundedRectangle(cornerRadius: 8).strokeBorder(Theme.line))
                    .onSubmit(take)
                if let work = engine.snapshotWork {
                    ProgressView().controlSize(.small)
                    Text(work).font(.system(size: 12)).foregroundStyle(Theme.buoy).fixedSize()
                } else {
                    Button("Take snapshot", action: take).buttonStyle(RowButton(isPrimary: true))
                }
            }
            .padding(16)
            Divider().overlay(Theme.line)
            ScrollView {
                LazyVStack(spacing: 0) {
                    if engine.snapshots.isEmpty {
                        EmptyState(title: "No snapshots",
                                   detail: "Take one before something risky. Going back takes about 2 seconds.",
                                   command: nil).frame(height: 240)
                    }
                    ForEach(engine.snapshots) { s in
                        SnapshotRow(snapshot: s, isDisabled: engine.snapshotWork != nil,
                                    onRestore: { restoring = s },
                                    onDelete: { Task { await engine.delete(s) } })
                        Divider().overlay(Theme.line)
                    }
                }
            }
            PageFooter(text: "Snapshots hold every container, image and volume, and share disk space with Docker until things change. Folders mounted from your Mac are not included.")
        }
        .task { await engine.refreshSnapshots() }
        .confirmationDialog("Go back to \(restoring?.title ?? "")?", isPresented: Binding(get: { restoring != nil }, set: { if !$0 { restoring = nil } })) {
            Button("Go back", role: .destructive) {
                if let s = restoring { Task { await engine.restore(s) } }
            }
        } message: {
            Text("Containers, images and volumes return to how they were then. Anything Docker changed since is lost, so take a snapshot first if you may want it.")
        }
    }

    private func take() {
        guard engine.snapshotWork == nil else { return }
        let n = name
        name = ""
        Task { await engine.takeSnapshot(name: n) }
    }
}

private struct SnapshotRow: View {
    let snapshot: Snapshot
    let isDisabled: Bool
    let onRestore: () -> Void
    let onDelete: () -> Void
    @State private var isHovered = false
    @State private var isConfirmingDelete = false

    var body: some View {
        HStack(spacing: 12) {
            Image(systemName: "clock.arrow.circlepath").foregroundStyle(Theme.soft).frame(width: 18)
            VStack(alignment: .leading, spacing: 2) {
                Text(snapshot.title).font(.system(size: 13, weight: .medium)).lineLimit(1)
                Text("\(snapshot.createdAt.formatted(.relative(presentation: .named))), \(snapshot.hasMemory ? "running containers carry on where they were" : "taken while asleep, containers start fresh")")
                    .font(.system(size: 11.5)).foregroundStyle(Theme.soft).lineLimit(1)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            if snapshot.hasMemory {
                Text("\(Bytes.disk(snapshot.memoryBytes)) memory").font(.system(size: 12)).monospacedDigit().foregroundStyle(Theme.soft)
                    .help("The saved memory of the VM. The disks are APFS clones and use space only as Docker changes after the snapshot.")
            }
            HStack(spacing: 6) {
                Button("Go back", action: onRestore).buttonStyle(RowButton(isPrimary: true))
                Button("Delete") { isConfirmingDelete = true }.buttonStyle(RowButton(isDestructive: true))
            }
            .opacity(isHovered && !isDisabled ? 1 : 0)
            .allowsHitTesting(isHovered && !isDisabled)
        }
        .padding(.horizontal, 16).padding(.vertical, 8)
        .frame(minHeight: 52)
        .background(isHovered ? Theme.hover : .clear)
        .contentShape(Rectangle())
        .onHover { isHovered = $0 }
        .confirmationDialog("Delete \(snapshot.title)?", isPresented: $isConfirmingDelete) {
            Button("Delete snapshot", role: .destructive, action: onDelete)
        } message: {
            Text("Docker as it is now is not affected.")
        }
    }
}
